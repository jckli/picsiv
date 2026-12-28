package commands

import (
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/jckli/picsiv/utils"
)

func TestTwitterPreview(t *testing.T) {
	post := &utils.Tweet{ID: "42", Sensitive: true}
	post.Media.All = []utils.TweetMedia{
		{Type: "photo", URL: "https://pbs.twimg.com/media/a.jpg?name=orig"},
		{Type: "photo", URL: "https://pbs.twimg.com/media/b.jpg"},
		{Type: "video", URL: "https://video.twimg.com/a.mp4"},
		{Type: "video", URL: "https://video.twimg.com.example.org/b.mp4"},
	}
	msg := twitterPreview(post, true, true, 1, 1, false)
	if len(msg.Embeds) != 2 || len(msg.Embeds[0].Fields) != 3 || msg.Embeds[0].Image.URL != post.Media.All[0].URL || msg.Embeds[0].URL != msg.Embeds[1].URL || msg.Content != post.Media.All[2].URL {
		t.Fatal("unexpected gallery or video")
	}
	blocked := twitterPreview(post, false, true, 1, 1, false)
	if len(blocked.Embeds) != 0 || blocked.Content == msg.Content {
		t.Fatal("sensitive post leaked across channels")
	}
}

func TestTwitterGallery(t *testing.T) {
	views := int64(124000)
	post := &utils.Tweet{ID: "42", Likes: 18294, Retweets: 2431, Replies: 128, Views: &views, CreatedTimestamp: 1666809958}
	post.Author.Name = "Artist"
	post.Author.Handle = "artist"
	for _, name := range []string{"a", "b", "c", "d"} {
		post.Media.All = append(post.Media.All, utils.TweetMedia{Type: "photo", URL: "https://pbs.twimg.com/media/" + name + ".jpg?name=orig"})
	}
	msg := twitterPreview(post, false, true, 1, 1, false)
	if len(msg.Embeds) != 4 {
		t.Fatal("missing photos")
	}
	first := msg.Embeds[0]
	if first.Title != "View post on X" || first.URL != "https://x.com/i/status/42" || first.Author.URL != "https://x.com/artist" {
		t.Fatal("missing post or profile link")
	}
	if first.Timestamp.Unix() != post.CreatedTimestamp || first.Footer.Text != "X/Twitter" || first.Footer.IconURL == "" {
		t.Fatal("incorrect footer")
	}
	if len(first.Fields) != 4 {
		t.Fatal("missing engagement fields")
	}
	for i, value := range []string{"18.3K", "2.4K", "128", "124K"} {
		field := first.Fields[i]
		if field.Value != value || field.Inline == nil || !*field.Inline {
			t.Fatalf("unexpected field %d: %+v", i, field)
		}
	}
	for i, e := range msg.Embeds {
		if e.URL != first.URL || e.Image.URL != post.Media.All[i].URL || i > 0 && (e.Author != nil || e.Footer != nil || len(e.Fields) != 0) {
			t.Fatalf("unexpected gallery item %d", i)
		}
	}
}

func TestTwitterPages(t *testing.T) {
	post := &utils.Tweet{ID: "2135061905672946000"}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		post.Media.All = append(post.Media.All, utils.TweetMedia{Type: "photo", URL: "https://pbs.twimg.com/media/" + name + ".jpg"})
	}
	checkNinePhotos(t, post)
}

func checkNinePhotos(t *testing.T, post *utils.Tweet) {
	t.Helper()
	for i, n := range []int{4, 4, 1} {
		msg := twitterPreview(post, false, true, i+1, 1, false)
		if len(msg.Embeds) != n || len(msg.Components) != 1 {
			t.Fatalf("page %d has %d images and %d rows", i+1, len(msg.Embeds), len(msg.Components))
		}
		for j, e := range msg.Embeds {
			if e.Image.URL != post.Media.All[i*4+j].URL {
				t.Fatal("incorrect photo order")
			}
		}
	}
}

func TestQuotePages(t *testing.T) {
	post := &utils.Tweet{ID: "42", Quote: &utils.Tweet{ID: "43"}}
	post.Quote.Author.Handle = "artist"
	for _, p := range []*utils.Tweet{post, post.Quote} {
		for _, name := range []string{"a", "b", "c", "d", "e"} {
			p.Media.All = append(p.Media.All, utils.TweetMedia{Type: "photo", URL: "https://pbs.twimg.com/media/" + p.ID + name + ".jpg"})
		}
	}
	for _, tc := range []struct {
		quoted       bool
		main, quote  int
		source       *utils.Tweet
		index        int
		toggle, next string
	}{
		{false, 2, 1, post, 4, "q:2:1", "3:1"},
		{true, 2, 1, post.Quote, 0, "2:1", "q:2:2"},
		{true, 2, 2, post.Quote, 4, "2:2", "q:2:3"},
		{false, 2, 2, post, 4, "q:2:2", "3:2"},
	} {
		msg := twitterPreview(post, false, true, tc.main, tc.quote, tc.quoted)
		if len(msg.Embeds) != min(4, 5-tc.index) || msg.Embeds[0].Image.URL != tc.source.Media.All[tc.index].URL || len(msg.Components) != 2 {
			t.Fatal("incorrect gallery")
		}
		for i, want := range []string{tc.next, tc.toggle} {
			row := msg.Components[i].(discord.ActionRowComponent)
			if got := row.Components[len(row.Components)-1].(discord.ButtonComponent).CustomID; got != "/twitter/42/page/"+want {
				t.Fatalf("unexpected navigation %s", got)
			}
		}
	}
	post.Quote.Sensitive = true
	for _, nsfw := range []bool{false, true} {
		post.Quote.Author.Protected = nsfw
		msg := twitterPreview(post, nsfw, true, 2, 1, true)
		if len(msg.Components) != 1 || msg.Embeds[0].Image.URL != post.Media.All[4].URL {
			t.Fatal("restricted quote visible")
		}
	}
}

func TestSingleMediaPages(t *testing.T) {
	quote := &utils.Tweet{ID: "43"}
	quote.Author.Handle = "artist"
	quote.Media.All = []utils.TweetMedia{{Type: "photo", URL: "https://pbs.twimg.com/a.jpg"}, {Type: "video", URL: "https://video.twimg.com/b.mp4"}}
	post := &utils.Tweet{ID: "42", Quote: quote}
	post.Media.All = quote.Media.All
	for _, quoted := range []bool{false, true} {
		first := twitterPreview(post, false, false, 1, 1, quoted)
		second := twitterPreview(post, false, false, 2, 2, quoted)
		if len(first.Components) != 2 || first.Embeds[0].Image.URL != post.Media.All[0].URL || first.Content != "" || second.Embeds[0].Image != nil || second.Content != post.Media.All[1].URL {
			t.Fatal("single mode mixed pages")
		}
	}
}
