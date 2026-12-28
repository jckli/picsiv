package utils

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestProfileCacheByArtist(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte("{}"))
	}))
	defer server.Close()
	t.Setenv("PIXIV_API_URL", server.URL)
	for _, id := range []string{"1", "1", "2"} {
		if _, err := RequestHibiApiUser(id); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("expected two profile requests, got %d", calls.Load())
	}
}
