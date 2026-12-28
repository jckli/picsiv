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
	msg := twitterPreview(discord.NewMessageCreate(), post, true, 1)
	if len(msg.Embeds) != 2 || msg.Embeds[0].Image.URL != post.Media.All[0].URL || msg.Embeds[0].URL != msg.Embeds[1].URL || msg.Content != post.Media.All[2].URL {
		t.Fatal("unexpected gallery or video")
	}
	blocked := twitterPreview(discord.NewMessageCreate(), post, false, 1)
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
	msg := twitterPreview(discord.NewMessageCreate(), post, false, 1)
	if len(msg.Embeds) != 4 {
		t.Fatal("missing photos")
	}
	first := msg.Embeds[0]
	if first.Title != "" || first.Author.URL != "https://x.com/i/status/42" || first.Timestamp.Unix() != post.CreatedTimestamp || first.Footer.Text != "❤️ 18.3K   🔁 2.4K   💬 128   👁️ 124K   ·   𝕏 Twitter" {
		t.Fatalf("unexpected preview: %+v", first)
	}
	for i, e := range msg.Embeds {
		if e.URL != first.URL || e.Image.URL != post.Media.All[i].URL || i > 0 && (e.Author != nil || e.Footer != nil) {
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
		msg := twitterPreview(discord.NewMessageCreate(), post, false, i+1)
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
