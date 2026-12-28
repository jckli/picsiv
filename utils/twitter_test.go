package utils

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type tweetTransport struct{ calls atomic.Int32 }

func (tr *tweetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body := `{"tweet":{"id":"123","author":{"screen_name":"artist"},"possibly_sensitive":true}}`
	if tr.calls.Add(1) == 1 {
		body = `{"tweet":{"id":"123","author":{"screen_name":"artist","protected":true}}}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestConcurrentTweets(t *testing.T) {
	tr := new(tweetTransport)
	old := client.Transport
	client.Transport = tr
	defer func() { client.Transport = old; tweets.Remove("123") }()
	if _, err := LookupTweet("123"); err == nil {
		t.Fatal("accepted protected post")
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			post, err := LookupTweet("123")
			if err != nil || !post.Sensitive {
				t.Error("invalid cached post")
			}
		}()
	}
	wg.Wait()
	if tr.calls.Load() != 2 {
		t.Fatalf("expected one rejection and one shared lookup, got %d", tr.calls.Load())
	}
}
