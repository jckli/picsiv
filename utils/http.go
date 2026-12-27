package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/valyala/fasthttp"
)

var client = &fasthttp.Client{
	ReadTimeout:         30 * time.Second,
	WriteTimeout:        10 * time.Second,
	MaxResponseBodySize: 32 << 20,
}

func getRequest(url string) ([]byte, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	req.SetRequestURI(url)
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)
	if err := client.Do(req, resp); err != nil {
		return nil, err
	}
	if resp.StatusCode() != fasthttp.StatusOK {
		return nil, fmt.Errorf("upstream HTTP %d", resp.StatusCode())
	}
	return resp.SwapBody(nil), nil
}

func getJSON[T any](url string) (T, error) {
	var result T
	data, err := getRequest(url)
	if err != nil {
		return result, err
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return result, fmt.Errorf("empty upstream response")
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	return result, nil
}
