package commands

import (
	"testing"

	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/utils"
)

func TestCachedPostUsesOriginalAndChecksChannel(t *testing.T) {
	b := dbot.New("test")
	art := &utils.HibiApiIllustResponse{SanityLevel: 5}
	art.MetaSinglePage.OriginalImageUrl = "https://i.pximg.net/img-original/test.png"
	art.ImageUrls.Large = "https://i.pximg.net/preview.jpg"
	parsed, ok := utils.ParseHibiApiIllust(art)
	if !ok {
		t.Fatal("invalid artwork")
	}
	b.Cache.Add("123", &utils.PixivPost{ParsedHibiApiIllust: parsed})
	embed, _, _, err := BuildPixivPost("123", true, b)
	if err != nil || embed.Image == nil || embed.Image.URL != "https://pximg.jackli.dev/img-original/test.png" {
		t.Fatalf("expected original image, got %v (%v)", embed.Image, err)
	}
	blocked, file, _, err := BuildPixivPost("123", false, b)
	if err != nil || blocked.Image != nil || file != nil {
		t.Fatal("cached image bypassed channel check")
	}
}

func TestNavigationKeepsCachedResultsIntact(t *testing.T) {
	items := []utils.HibiApiIllustResponse{{ID: 1, XRestrict: 1}, {ID: 2}}
	safe := visibleArtworks(items, false)
	all := visibleArtworks(items, true)
	if len(safe) != 1 || safe[0].ID != 2 || len(all) != 2 || all[0].ID != 1 {
		t.Fatal("filtering changed the shared page")
	}
}
