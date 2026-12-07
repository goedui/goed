package platform

import "io"

type FetchRequest struct {
	Method, URL string
	Headers     map[string]string
	Body        []byte
}

type FetchResponse struct {
	Status      int
	ContentType string
	Body        io.ReadCloser
}
