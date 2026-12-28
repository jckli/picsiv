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
	msg := twitterPreview(discord.NewMessageCreate(), post, true, 1, 1)
	if len(msg.Embeds) != 2 || len(msg.Embeds[0].Fields) != 3 || msg.Embeds[0].Image.URL != post.Media.All[0].URL || msg.Embeds[0].URL != msg.Embeds[1].URL || msg.Content != post.Media.All[2].URL {
		t.Fatal("unexpected gallery or video")
	}
	blocked := twitterPreview(discord.NewMessageCreate(), post, false, 1, 1)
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
	msg := twitterPreview(discord.NewMessageCreate(), post, false, 1, 1)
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
		msg := twitterPreview(discord.NewMessageCreate(), post, false, i+1, 1)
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
	msg := twitterPreview(discord.NewMessageCreate(), post, false, 2, 1)
	if len(msg.Embeds) != 5 || len(msg.Components) != 2 || msg.Embeds[0].Image.URL != post.Media.All[4].URL || msg.Embeds[1].Image.URL != post.Quote.Media.All[0].URL || msg.Embeds[1].Author.URL != "https://x.com/artist" {
		t.Fatal("incorrect gallery or attribution")
	}
	for i, want := range []string{"/twitter/42/page/1:1", "/twitter/42/page/2:2"} {
		row := msg.Components[i].(discord.ActionRowComponent)
		if row.Components[i*2].(discord.ButtonComponent).CustomID != want {
			t.Fatal("navigation lost the other gallery's page")
		}
	}
	post.Quote.Sensitive = true
	msg = twitterPreview(discord.NewMessageCreate(), post, false, 2, 1)
	if len(msg.Embeds) != 2 || msg.Embeds[1].Image != nil || len(msg.Components) != 1 {
		t.Fatal("sensitive quote exposed")
	}
	post.Quote.Author.Protected = true
	if len(twitterPreview(discord.NewMessageCreate(), post, true, 2, 1).Embeds) != 1 {
		t.Fatal("protected quote exposed")
	}
}
