//go:build !js || !wasm

package platform

import (
	"bytes"
	"context"
	"net/http"
)

func Fetch(ctx context.Context, r FetchRequest) (FetchResponse, error) {
	request, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bytes.NewReader(r.Body))
	if err != nil {
		return FetchResponse{}, err
	}
	for name, value := range r.Headers {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return FetchResponse{}, err
	}
	return FetchResponse{Status: response.StatusCode, ContentType: response.Header.Get("Content-Type"), Body: response.Body}, nil
}
