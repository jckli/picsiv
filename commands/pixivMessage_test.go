package commands

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/disgoorg/disgo/discord"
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
	msg, err := BuildPixivPost("123", true, true, b)
	if err != nil || msg.Embeds[0].Image == nil || msg.Embeds[0].Image.URL != "https://pximg.jackli.dev/img-original/test.png" {
		t.Fatalf("expected original image, got %v (%v)", msg.Embeds[0].Image, err)
	}
	blocked, err := BuildPixivPost("123", false, true, b)
	if err != nil || blocked.Embeds[0].Image != nil || len(blocked.Files) != 0 {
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

func TestConcurrentPostLookups(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte(`{"image_urls":{"large":"https://i.pximg.net/test.jpg"}}`))
	}))
	defer server.Close()
	t.Setenv("PIXIV_API_URL", server.URL)
	b := dbot.New("test")
	if _, err := loadPixivPost("123", b); err == nil {
		t.Fatal("expected upstream error")
	}
	var group sync.WaitGroup
	for range 16 {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := loadPixivPost("123", b); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	if calls.Load() != 2 {
		t.Fatalf("expected one failed request and one retry, got %d", calls.Load())
	}
}

func TestPixivGallery(t *testing.T) {
	urls := []string{"a", "b", "c", "d", "e"}
	post := &utils.PixivPost{ParsedHibiApiIllust: &utils.ParsedHibiApiIllust{Urls: urls}}
	for _, tc := range []struct {
		grid           bool
		page, start, n int
		counter        string
	}{
		{true, 1, 0, 4, "1/2"}, {true, 2, 4, 1, "2/2"}, {false, 3, 2, 1, "3/5"}, {true, 5, 4, 1, "2/2"},
	} {
		msg := pixivGallery("42", post, tc.page, tc.grid)
		if len(msg.Embeds) != tc.n || len(msg.Components) != 1 {
			t.Fatal("unexpected gallery size")
		}
		for i, e := range msg.Embeds {
			if e.Image.URL != urls[tc.start+i] || e.URL != "https://www.pixiv.net/artworks/42" {
				t.Fatal("incorrect artwork or order")
			}
		}
		row := msg.Components[0].(discord.ActionRowComponent)
		if row.Components[1].(discord.ButtonComponent).Label != tc.counter {
			t.Fatal("wrong page count")
		}
	}
}

func TestPixivStats(t *testing.T) {
	e := artworkEmbed("42", &utils.PixivPost{ParsedHibiApiIllust: &utils.ParsedHibiApiIllust{}, Views: 1200000, Bookmarks: 999995})
	if len(e.Fields) != 0 || e.Description != "`👀1.2M 🔖1M`" {
		t.Fatal(e.Description)
	}
}

func TestPixivFooter(t *testing.T) {
	for tags, want := range map[string]string{"": "Pixiv", "#art #sky": "Pixiv · #art #sky"} {
		footer := artworkEmbed("42", &utils.PixivPost{ParsedHibiApiIllust: &utils.ParsedHibiApiIllust{}, Tags: tags}).Footer
		if footer == nil || footer.IconURL == "" || footer.Text != want {
			t.Fatalf("unexpected footer: %+v", footer)
		}
	}
}
