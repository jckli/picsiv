package commands

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/jckli/picsiv/dbot"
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

func twitterPreview(msg discord.MessageCreate, t *utils.Tweet, nsfw bool, page int) discord.MessageCreate {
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
	media := t.Media.All
	if len(media) > 4 {
		msg = msg.WithComponents(pageButtons("/twitter/"+t.ID+"/page/", page, (len(media)+3)/4)...)
		media = media[(page-1)*4 : min(page*4, len(media))]
	}
	for _, m := range media {
		switch m.Type {
		case "photo":
			if !strings.HasPrefix(m.URL, "https://pbs.twimg.com/") {
				continue
			}
			if embeds[0].Image == nil {
				embeds[0] = embeds[0].WithImage(m.URL)
			} else {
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

func twitterPage(e *handler.ComponentEvent, b *dbot.Bot) error {
	if e.GuildID() == nil || !b.Settings.Get(e.GuildID().String()).Twitter {
		return e.CreateMessage(privateMessage("Twitter previews are disabled."))
	}
	channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel)
	if !ok {
		return e.CreateMessage(privateMessage("Channel unavailable."))
	}
	if err := e.DeferUpdateMessage(); err != nil {
		return err
	}
	t, err := utils.LookupTweet(e.Vars["id"])
	if err != nil {
		return err
	}
	page, err := strconv.Atoi(e.Vars["page"])
	if err != nil || page < 1 || page > (len(t.Media.All)+3)/4 {
		return fmt.Errorf("invalid Twitter page")
	}
	msg := twitterPreview(discord.NewMessageCreate(), t, channelNSFW(channel, e.Client()), page)
	_, err = e.UpdateInteractionResponse(discord.NewMessageUpdate().WithContent(msg.Content).WithEmbeds(msg.Embeds...).WithComponents(msg.Components...).WithAllowedMentions(&discord.AllowedMentions{}))
	return err
}
