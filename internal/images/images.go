// Package images keeps the artwork of TMDB on disk.
package images

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/victor141516/Nestrr/internal/store"
)

const maxImageBytes = 20 << 20

// Cache stores every size of an image as an immutable file.
type Cache struct {
	Dir, BaseURL string
	HTTP         *http.Client
	Store        *store.Store
	Log          *slog.Logger
}

var sizes = map[string]bool{
	"w92": true, "w154": true, "w185": true, "w300": true, "w342": true,
	"w500": true, "w780": true, "w1280": true, "h632": true, "original": true,
}

func ValidSize(size string) bool { return sizes[size] }

var (
	upstreamPath = regexp.MustCompile(`^/[A-Za-z0-9_-]+\.(jpg|jpeg|png|webp|svg)$`)
	assetName    = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(jpg|jpeg|png|webp)$`)
)

// ValidPath tells whether a path may name an image of TMDB. Anybody can ask
// for images, so nothing else is ever downloaded or stored.
func ValidPath(path string) bool { return upstreamPath.MatchString(path) }

// ValidName tells whether a name may belong to a stored image.
func ValidName(name string) bool { return assetName.MatchString(name) }

// File returns where a stored image is.
func (c *Cache) File(name string) string { return filepath.Join(c.Dir, name) }

// ETag identifies the content of a stored image, which never changes.
func ETag(name string) string { return `"` + strings.TrimSuffix(name, filepath.Ext(name)) + `"` }

// Ensure downloads an image unless it is already stored, and returns its name.
func (c *Cache) Ensure(ctx context.Context, path, size string) (string, error) {
	if !ValidPath(path) || !ValidSize(size) {
		return "", errors.New("invalid TMDB image")
	}
	key := "tmdb-image:" + size + ":" + path
	if size == "original" {
		key = path // as they were named before there were sizes
	}
	extension := filepath.Ext(path)
	if extension == ".svg" {
		extension = ".jpg"
	}
	sum := sha256.Sum256([]byte(key))
	name := hex.EncodeToString(sum[:]) + extension
	if _, err := os.Stat(c.File(name)); err == nil {
		return name, nil
	}
	contentType, err := c.download(ctx, c.url(path, size), name)
	if err != nil {
		return "", err
	}
	if err := c.Store.PutImageAsset(ctx, key, name, cmp.Or(contentType, mime.TypeByExtension(extension))); err != nil {
		c.Log.Warn("artwork could not be registered", "operation", "images.cache", "name", name, "error", err) // it is only counted
	}
	return name, nil
}

func (c *Cache) download(ctx context.Context, target, name string) (contentType string, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return "", fmt.Errorf("image upstream returned HTTP %d", response.StatusCode)
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(c.Dir, name+".*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	written, err := io.Copy(file, io.LimitReader(response.Body, maxImageBytes+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	if written > maxImageBytes {
		return "", errors.New("image exceeds cache size limit")
	}
	if err := os.Rename(file.Name(), c.File(name)); err != nil {
		// Another request may have stored the same image first.
		if _, statErr := os.Stat(c.File(name)); statErr != nil {
			return "", err
		}
	}
	return response.Header.Get("Content-Type"), nil
}

// url replaces the size that the configured address may end with.
func (c *Cache) url(path, size string) string {
	base := strings.TrimRight(c.BaseURL, "/")
	if slash := strings.LastIndex(base, "/"); slash >= 0 && ValidSize(base[slash+1:]) {
		base = base[:slash]
	}
	return base + "/" + size + path
}
