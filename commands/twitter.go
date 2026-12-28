package commands

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/jckli/picsiv/utils"
)

func compactCount(n int64) string {
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	value := float64(n)
	unit := 0
	for value >= 999.95 && unit < 3 {
		value /= 1000
		unit++
	}
	return strings.TrimSuffix(strconv.FormatFloat(value, 'f', 1, 64), ".0") + []string{"", "K", "M", "B"}[unit]
}

func twitterPreview(msg discord.MessageCreate, t *utils.Tweet, nsfw bool) discord.MessageCreate {
	if t.Sensitive && !nsfw {
		return msg.WithContent("This post is marked sensitive. Open it in an age-restricted channel.")
	}
	original := "https://x.com/i/status/" + t.ID
	text := t.Text
	if len(text) > 4000 {
		text = strings.ToValidUTF8(text[:3997], "") + "…"
	}
	stats := fmt.Sprintf("❤️ %s   🔁 %s   💬 %s", compactCount(t.Likes), compactCount(t.Retweets), compactCount(t.Replies))
	if t.Views != nil {
		stats += "   👁️ " + compactCount(*t.Views)
	}
	embed := discord.NewEmbed().WithURL(original).WithAuthorURL(original).
		WithAuthorName(fmt.Sprintf("%s (@%s)", t.Author.Name, t.Author.Handle)).
		WithDescription(text).WithColor(0x1d9bf0).
		WithFooterText(stats + "   ·   𝕏 Twitter")
	if t.CreatedTimestamp > 0 {
		embed = embed.WithTimestamp(time.Unix(t.CreatedTimestamp, 0).UTC())
	}
	if strings.HasPrefix(t.Author.Avatar, "https://pbs.twimg.com/") {
		embed = embed.WithAuthorIcon(t.Author.Avatar)
	}
	embeds := []discord.Embed{embed}
	var videos []string
	for _, m := range t.Media.All {
		switch m.Type {
		case "photo":
			if !strings.HasPrefix(m.URL, "https://pbs.twimg.com/") {
				continue
			}
			if embeds[0].Image == nil {
				embeds[0] = embeds[0].WithImage(m.URL)
			} else {
				// Discord groups images that share the same embed URL.
				embeds = append(embeds, discord.NewEmbed().WithURL(original).WithImage(m.URL))
			}
		case "video", "gif":
			if strings.HasPrefix(m.URL, "https://video.twimg.com/") && !strings.ContainsAny(m.URL, " \r\n\t<>") {
				videos = append(videos, m.URL)
			}
		}
	}
	if len(videos) > 0 {
		links := strings.Join(videos, "\n")
		if len(links) > 2000 {
			return msg.WithContent("https://fixupx.com/i/status/" + t.ID)
		}
		msg = msg.WithContent(links)
	}
	return msg.WithEmbeds(embeds...)
}
