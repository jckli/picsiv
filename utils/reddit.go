package utils

import (
	"crypto/rand"
	"strconv"
)

type RedditResponse struct {
	Status int `json:"status"`
	Data   struct {
		Illust string `json:"illust"`
		Nsfw   bool   `json:"nsfw"`
	} `json:"data"`
}

func RequestReddit(subreddit, timeperiod string, nsfw bool) (*RedditResponse, error) {
	rs := generateRandomString(10)
	if timeperiod != "" {
		timeperiod = "&timeperiod=" + timeperiod
	}
	url := "https://reddit.jackli.dev/" + subreddit + "/api?_=" + rs + timeperiod + "&nsfw=" + strconv.FormatBool(
		nsfw,
	)
	return getJSON[*RedditResponse](url)
}

func generateRandomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	_, err := rand.Read(b)
	if err != nil {
		return ""
	}

	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}

	return string(b)
}
