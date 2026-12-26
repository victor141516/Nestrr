package integrations

import (
	"bytes"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

func validInfoHash(hash string) bool {
	if len(hash) != 40 && len(hash) != 64 {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

// magnetInfoHash returns the hash of a magnet link as qBittorrent reports it.
// Only real magnet links qualify: anything else would make qBittorrent fetch an
// address of the user's choice.
func magnetInfoHash(link string) (hash string, ok bool) {
	parsed, err := url.Parse(link)
	if err != nil || !strings.EqualFold(parsed.Scheme, "magnet") {
		return "", false
	}
	for _, topic := range parsed.Query()["xt"] {
		const prefix = "urn:btih:"
		if len(topic) <= len(prefix) || !strings.EqualFold(topic[:len(prefix)], prefix) {
			continue
		}
		hash = strings.ToLower(topic[len(prefix):])
		if len(hash) == 32 { // the same hash, written in base 32
			if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(hash)); err == nil {
				hash = hex.EncodeToString(raw)
			}
		}
		return hash, true
	}
	return "", false
}

func torrentInfoHash(data []byte) (string, error) {
	if len(data) < 2 || data[0] != 'd' {
		return "", errors.New("torrent is not a bencoded dictionary")
	}
	for pos := 1; pos < len(data) && data[pos] != 'e'; {
		key, next, err := bencodedString(data, pos)
		if err != nil {
			return "", err
		}
		start := next
		end, err := skipBencoded(data, start, 0)
		if err != nil {
			return "", err
		}
		if key == "info" {
			sum := sha1.Sum(data[start:end])
			return hex.EncodeToString(sum[:]), nil
		}
		pos = end
	}
	return "", errors.New("torrent has no info dictionary")
}

func bencodedString(data []byte, pos int) (string, int, error) {
	colon := pos
	for colon < len(data) && data[colon] >= '0' && data[colon] <= '9' {
		colon++
	}
	if colon == pos || colon >= len(data) || data[colon] != ':' {
		return "", 0, errors.New("invalid bencoded string")
	}
	length, err := strconv.Atoi(string(data[pos:colon]))
	start := colon + 1
	if err != nil || length < 0 || length > len(data)-start {
		return "", 0, errors.New("invalid bencoded string length")
	}
	return string(data[start : start+length]), start + length, nil
}

func skipBencoded(data []byte, pos, depth int) (int, error) {
	if pos >= len(data) || depth > 100 {
		return 0, errors.New("invalid bencoded value")
	}
	switch data[pos] {
	case 'i':
		end := bytes.IndexByte(data[pos+1:], 'e')
		if end < 1 {
			return 0, errors.New("invalid bencoded integer")
		}
		return pos + 1 + end + 1, nil
	case 'l', 'd':
		pos++
		for pos < len(data) && data[pos] != 'e' {
			var err error
			pos, err = skipBencoded(data, pos, depth+1)
			if err != nil {
				return 0, err
			}
		}
		if pos >= len(data) {
			return 0, errors.New("unterminated bencoded collection")
		}
		return pos + 1, nil
	default:
		_, next, err := bencodedString(data, pos)
		return next, err
	}
}
