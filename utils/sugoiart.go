package utils

type SugoiArtResponse struct {
	Status      int    `json:"status"`
	Url         string `json:"url"`
	Sha         string `json:"sha"`
	Orientation string `json:"orientation"`
}

func RequestSugoiArt(orientation string) (*SugoiArtResponse, error) {
	url := "https://api.art.hayasaka.moe/v1/art/random"
	if orientation != "" {
		url += "?o=" + orientation
	}
	return getJSON[*SugoiArtResponse](url)
}
