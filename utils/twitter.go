package utils

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
)

type TweetMedia struct{ Type, URL string }
type Tweet struct {
	Quote                    *Tweet
	ID, Text                 string
	Replies, Retweets, Likes int64
	Views                    *int64
	CreatedTimestamp         int64 `json:"created_timestamp"`
	Sensitive                bool  `json:"possibly_sensitive"`
	Author                   struct {
		Name      string
		Handle    string `json:"screen_name"`
		Avatar    string `json:"avatar_url"`
		Protected bool
	}
	Media struct{ All []TweetMedia }
}

var tweets = LoadCache[*Tweet]{LRU: expirable.NewLRU[string, *Tweet](256, nil, 2*time.Minute)}

func LookupTweet(id string) (*Tweet, error) {
	return tweets.Load(id, func(id string) (*Tweet, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.fxtwitter.com/status/"+id, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Picsiv (https://github.com/jckli/picsiv)")
		response, err := requestJSON[struct{ Tweet *Tweet }](req, 1<<20)
		if err != nil {
			return nil, err
		}
		t := response.Tweet
		if t == nil || t.ID != id || t.Author.Protected || t.Author.Handle == "" {
			return nil, fmt.Errorf("invalid or unavailable post")
		}
		tweets.Add(id, t)
		return t, nil
	})
}
