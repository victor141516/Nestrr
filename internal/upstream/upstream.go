// Package upstream sends requests to services whose credentials travel in the
// URL.
package upstream

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Do is client.Do, except that a failure does not reveal the URL. The errors
// of net/http quote it, and errors end up in logs.
func Do(client *http.Client, request *http.Request) (*http.Response, error) {
	response, err := client.Do(request)
	var failure *url.Error
	if errors.As(err, &failure) {
		return nil, fmt.Errorf("%s %s: %w", failure.Op, request.URL.Host, failure.Err)
	}
	return response, err
}
