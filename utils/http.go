package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

var client = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

const maxResponseSize = 32 << 20

func getJSON[T any](url string) (T, error) {
	var result T
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return result, err
	}
	return requestJSON[T](req, maxResponseSize)
}

func requestJSON[T any](req *http.Request, limit int) (T, error) {
	var result T
	resp, err := client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return result, err
	}
	if len(data) > limit {
		return result, fmt.Errorf("upstream response too large")
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return result, fmt.Errorf("empty upstream response")
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	return result, nil
}
