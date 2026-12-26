// Package plarr is the client of the player.
package plarr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client knows the player by two addresses: the one of the browser and the one
// inside the network.
type Client struct {
	PublicHost, InternalHost, APIKey string
	HTTP                             *http.Client
}

// The ways in which a request to Plarr can fail.
var (
	ErrUnreachable     = errors.New("Plarr is unreachable")
	ErrRejected        = errors.New("Plarr rejected the request")
	ErrInvalidResponse = errors.New("Plarr returned an invalid response")
)

// Room is a watch party.
type Room struct {
	RoomID    string `json:"roomId"`
	PlayerURL string `json:"playerUrl"`
}

// MediaID identifies a file by its path inside the library.
func MediaID(relativePath string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(relativePath))
}

func (c *Client) Configured() bool { return c.PublicHost != "" }

func (c *Client) PlayerURL(mediaID string) string { return c.PublicHost + "/#/play/" + mediaID }

// DownloadURL returns where the original file is, for whoever has the token.
func (c *Client) DownloadURL(mediaID, token string) string {
	target := c.PublicHost + "/api/v1/media/" + mediaID + "/download/original"
	if token != "" {
		target += "?" + url.Values{"playback_token": {token}}.Encode()
	}
	return target
}

// Grant asks for permission to play one file. It is empty when Plarr does not
// need any.
func (c *Client) Grant(ctx context.Context, mediaID string) (token string, err error) {
	if c.APIKey == "" {
		return "", nil
	}
	var grant struct {
		PlaybackToken string `json:"playbackToken"`
	}
	if err = c.create(ctx, "/api/v1/auth/playback-grants", mediaID, &grant); err == nil && grant.PlaybackToken == "" {
		err = ErrInvalidResponse
	}
	return grant.PlaybackToken, err
}

func (c *Client) CreateRoom(ctx context.Context, mediaID string) (Room, error) {
	var room Room
	err := c.create(ctx, "/api/v1/watch-parties", mediaID, &room)
	if err == nil && (room.RoomID == "" || room.PlayerURL == "") {
		err = ErrInvalidResponse
	}
	return room, err
}

func (c *Client) create(ctx context.Context, path, mediaID string, answer any) error {
	body, err := json.Marshal(map[string]string{"apiKey": c.APIKey, "mediaId": mediaID})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.InternalHost+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		return fmt.Errorf("%w: status %d", ErrRejected, response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(answer); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidResponse, err)
	}
	return nil
}

func (c *Client) Healthy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.InternalHost+"/healthz", nil)
	if err != nil {
		return false
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode/100 == 2
}
