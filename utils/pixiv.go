package utils

import (
	"github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/net/html"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
)

type HibiApiIllustResponse struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	ImageUrls struct {
		SquareMedium string `json:"square_medium"`
		Medium       string `json:"medium"`
		Large        string `json:"large"`
	} `json:"image_urls"`
	Caption  string `json:"caption"`
	Restrict int    `json:"restrict"`
	User     struct {
		ID               int64  `json:"id"`
		Name             string `json:"name"`
		Account          string `json:"account"`
		ProfileImageUrls struct {
			Medium string `json:"medium"`
		} `json:"profile_image_urls"`
		IsFollowed bool `json:"is_followed"`
	} `json:"user"`
	Tags []struct {
		Name           string `json:"name"`
		TranslatedName string `json:"translated_name"`
	} `json:"tags"`
	Tools          []string `json:"tools"`
	CreateDate     string   `json:"create_date"`
	PageCount      int      `json:"page_count"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	SanityLevel    int      `json:"sanity_level"`
	XRestrict      int      `json:"x_restrict"`
	Series         any      `json:"series"`
	MetaSinglePage struct {
		OriginalImageUrl string `json:"original_image_url"`
	} `json:"meta_single_page"`
	MetaPages []struct {
		ImageUrls struct {
			SquareMedium string `json:"square_medium"`
			Medium       string `json:"medium"`
			Large        string `json:"large"`
			Original     string `json:"original"`
		} `json:"image_urls"`
	} `json:"meta_pages"`
	TotalView            int  `json:"total_view"`
	TotalBookmarks       int  `json:"total_bookmarks"`
	IsBookmarked         bool `json:"is_bookmarked"`
	Visible              bool `json:"visible"`
	IsMuted              bool `json:"is_muted"`
	TotalComments        int  `json:"total_comments"`
	IllustAIType         int  `json:"illust_ai_type"`
	IllustBookStyle      int  `json:"illust_book_style"`
	CommentAccessControl int  `json:"comment_access_control"`
}

type PixivPost struct {
	*ParsedHibiApiIllust
	Title, Author, Account, Avatar, Tags string
	AuthorID                             int64
	Views, Bookmarks                     int
}

type ParsedHibiApiIllust struct {
	Nsfw    bool
	Urls    []string
	Ugoira  bool
	Caption string
}

type HibiApiUgoiraResponse struct {
	ZipUrls struct {
		Medium string `json:"medium"`
	} `json:"zip_urls"`
	Frames []struct {
		File  string `json:"file"`
		Delay int    `json:"delay"`
	} `json:"frames"`
}

type PximgApiResponse struct {
	Status int `json:"status"`
	Data   struct {
		Illust     string `json:"illust"`
		IllustPath string `json:"illust_path"`
		Nsfw       bool   `json:"nsfw"`
	} `json:"data"`
}

func FormatTags(tags []struct {
	Name           string `json:"name"`
	TranslatedName string `json:"translated_name"`
}) string {
	if len(tags) == 0 {
		return ""
	}
	result := make([]string, 0, min(len(tags), 8))
	maxTags := 8
	if len(tags) < maxTags {
		maxTags = len(tags)
	}
	for i := 0; i < maxTags; i++ {
		tagName := tags[i].Name
		tagName = strings.ReplaceAll(tagName, " ", "_")
		result = append(result, "#"+tagName)
	}
	formatted := strings.Join(result, " ")
	if len(formatted) > 180 {
		if idx := strings.LastIndex(formatted[:180], " "); idx != -1 {
			formatted = formatted[:idx]
		} else {
			formatted = formatted[:180]
		}
	}
	return formatted
}

var markdownConverter = func() *converter.Converter {
	c := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
		),
	)
	c.Register.RendererFor("a", converter.TagTypeInline, renderChildrenOnly, converter.PriorityEarly)
	return c
}()

func ConvertMarkdown(raw string) string {
	cleaned, err := markdownConverter.ConvertString(raw)
	if err != nil {
		return raw
	}
	return cleaned
}

func GetPublicApiUrl() string {
	publicUrl := os.Getenv("PIXIV_PUBLIC_API_URL")
	if publicUrl != "" {
		return strings.TrimSuffix(publicUrl, "/")
	}
	apiUrl := os.Getenv("PIXIV_API_URL")
	if strings.HasPrefix(apiUrl, "http://python-monoapi-service") {
		return "https://pymapi.hayasaka.moe"
	}
	return strings.TrimSuffix(apiUrl, "/")
}

func RequestPximgApi(mode, date string, nsfw bool) (*PximgApiResponse, error) {
	rs := generateRandomString(10)
	if mode != "" {
		mode = "&mode=" + mode
	}
	if date != "" {
		date = "&date=" + date
	}

	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/illust/ranking/random/api" + "?_=" + rs + mode + date + "&nsfw=" + strconv.FormatBool(
		nsfw,
	)
	respBody, err := getJSON[*PximgApiResponse](url)
	if err != nil {
		return nil, err
	}

	if respBody.Data.Illust == "" && respBody.Data.IllustPath != "" {
		respBody.Data.Illust = respBody.Data.IllustPath
	}

	return respBody, nil
}

func ConvertPixivImage(original string) string {
	if path, ok := strings.CutPrefix(original, "https://i.pximg.net/"); ok {
		return "https://pximg.jackli.dev/" + path
	}
	return original
}

type HibiApiUserResponse struct {
	User struct {
		ID               int64  `json:"id"`
		Name             string `json:"name"`
		Account          string `json:"account"`
		ProfileImageUrls struct {
			Medium string `json:"medium"`
		} `json:"profile_image_urls"`
		Comment string `json:"comment"`
	} `json:"user"`
	Profile struct {
		TotalIllusts     int `json:"total_illusts"`
		TotalManga       int `json:"total_manga"`
		TotalFollowUsers int `json:"total_follow_users"`
	} `json:"profile"`
}

var profiles = expirable.NewLRU[string, *HibiApiUserResponse](24, nil, 30*time.Second)

func RequestHibiApiUser(id string) (*HibiApiUserResponse, error) {
	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/user/" + id + "/details"
	if user, ok := profiles.Get(url); ok {
		return user, nil
	}
	user, err := getJSON[*HibiApiUserResponse](url)
	if err == nil {
		profiles.Add(url, user)
	}
	return user, err
}

// Navigation buttons reuse the same page. Callers must leave cached slices intact.
var artworkLists = expirable.NewLRU[string, []HibiApiIllustResponse](24, nil, 30*time.Second)

func artworkList(url string) ([]HibiApiIllustResponse, error) {
	if items, ok := artworkLists.Get(url); ok {
		return items, nil
	}
	items, err := getJSON[[]HibiApiIllustResponse](url)
	if err == nil && len(items) > 0 {
		artworkLists.Add(url, items)
	}
	return items, err
}

func RequestHibiApiUserIllusts(id string) ([]HibiApiIllustResponse, error) {
	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/user/" + id + "/illusts"
	return artworkList(url)
}

func RequestHibiApiRanking(mode, date string) ([]HibiApiIllustResponse, error) {
	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/illust/ranking"
	var params []string
	if mode != "" {
		params = append(params, "mode="+mode)
	}
	if date != "" {
		params = append(params, "date="+date)
	}
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	return artworkList(url)
}

func RequestHibiApiSearch(word, target, sort string) ([]HibiApiIllustResponse, error) {
	reqUrl := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/illust/search?word=" + url.QueryEscape(word)
	if target != "" {
		reqUrl += "&target=" + url.QueryEscape(target)
	}
	if sort != "" {
		reqUrl += "&sort=" + url.QueryEscape(sort)
	}

	return artworkList(reqUrl)
}

func RequestHibiApiIllust(id string) (*HibiApiIllustResponse, error) {
	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/illust/" + id + "/details"
	return getJSON[*HibiApiIllustResponse](url)
}

func RequestHibiApiUgoira(id string) (*HibiApiUgoiraResponse, error) {
	url := os.Getenv("PIXIV_API_URL") + "/v1/pixiv/ugoira_metadata/" + id
	return getJSON[*HibiApiUgoiraResponse](url)
}

func ParseHibiApiIllust(illust *HibiApiIllustResponse) (*ParsedHibiApiIllust, bool) {
	if illust == nil {
		return nil, false
	}
	result := &ParsedHibiApiIllust{
		Nsfw:    illust.SanityLevel >= 5 || illust.XRestrict >= 1,
		Ugoira:  illust.Type == "ugoira",
		Caption: ConvertMarkdown(illust.Caption),
	}
	if len(illust.MetaPages) == 0 {
		asset := firstImage(illust.MetaSinglePage.OriginalImageUrl, illust.ImageUrls.Large, illust.ImageUrls.Medium)
		if asset == "" {
			return result, result.Ugoira
		}
		result.Urls = []string{asset}
		return result, true
	}
	result.Urls = make([]string, len(illust.MetaPages))
	for i, page := range illust.MetaPages {
		asset := firstImage(page.ImageUrls.Original, page.ImageUrls.Large, page.ImageUrls.Medium)
		if asset == "" {
			return nil, false
		}
		result.Urls[i] = asset
	}
	return result, true
}

func firstImage(urls ...string) string {
	for _, url := range urls {
		if strings.HasPrefix(url, "https://i.pximg.net/") {
			return ConvertPixivImage(url)
		}
	}
	return ""
}

func renderChildrenOnly(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	href := dom.GetAttributeOr(node, "href", "")
	w.WriteString(href)
	return converter.RenderSuccess
}
