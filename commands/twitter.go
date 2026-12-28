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

func twitterPreview(msg discord.MessageCreate, t *utils.Tweet, nsfw bool, page, quotePage int) discord.MessageCreate {
	if t.Sensitive && !nsfw {
		return msg.WithContent("This post is marked sensitive. Open it in an age-restricted channel.")
	}
	q := t.Quote
	if q != nil && (q.Author.Protected || q.Author.Handle == "" || !numericPattern.MatchString(q.ID) || q.ID == t.ID) {
		q = nil
	}
	limit := 4000
	if q != nil {
		limit = 2500
	}
	prefix := "/twitter/" + t.ID + "/page/"
	msg = appendTweet(msg, t, page, limit, prefix+"%d:"+strconv.Itoa(quotePage), false)
	if q == nil {
		return msg
	}
	if q.Sensitive && !nsfw {
		return msg.AddEmbeds(discord.NewEmbed().WithDescription("The quoted post is marked sensitive."))
	}
	return appendTweet(msg, q, quotePage, limit, prefix+strconv.Itoa(page)+":%d", true)
}

func appendTweet(msg discord.MessageCreate, t *utils.Tweet, page, limit int, pattern string, quoted bool) discord.MessageCreate {
	title, label, color := "View post on X", "Post ", 0x1d9bf0
	if quoted {
		title, label, color = "↳ View quoted post", "Quote ", 0x15689e
	}
	original := "https://x.com/i/status/" + t.ID
	text := t.Text
	if len(text) > limit {
		text = strings.ToValidUTF8(text[:limit-3], "") + "…"
	}
	embed := discord.NewEmbed().WithTitle(title).WithURL(original).
		WithAuthorName(fmt.Sprintf("%s (@%s)", t.Author.Name, t.Author.Handle)).
		WithAuthorURL("https://x.com/"+t.Author.Handle).
		WithDescription(text).WithColor(color).
		AddField("❤️", compactCount(t.Likes), true).
		AddField("🔁", compactCount(t.Retweets), true).
		AddField("💬", compactCount(t.Replies), true).
		WithFooterIcon("https://abs.twimg.com/responsive-web/client-web/icon-ios.77d25eba.png").
		WithFooterText("X/Twitter")
	if t.Views != nil {
		embed = embed.AddField("👀", compactCount(*t.Views), true)
	}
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
		total := (len(media) + 3) / 4
		page = min(total, max(1, page))
		msg = msg.AddComponents(pageButtons(pattern, label, page, total)...)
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
		if len(links) > 999 {
			links = "https://fixupx.com/i/status/" + t.ID
		}
		if msg.Content != "" {
			links = msg.Content + "\n" + links
		}
		msg = msg.WithContent(links)
	}
	return msg.AddEmbeds(embeds...)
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
	main, quote, paired := strings.Cut(e.Vars["page"], ":")
	if !paired {
		quote = "1"
	}
	page, err := strconv.Atoi(main)
	quotePage, quoteErr := strconv.Atoi(quote)
	if err != nil || quoteErr != nil || page < 1 || quotePage < 1 {
		return fmt.Errorf("invalid Twitter page")
	}
	msg := twitterPreview(discord.NewMessageCreate(), t, channelNSFW(channel, e.Client()), page, quotePage)
	_, err = e.UpdateInteractionResponse(discord.NewMessageUpdate().WithContent(msg.Content).WithEmbeds(msg.Embeds...).WithComponents(msg.Components...).WithAllowedMentions(&discord.AllowedMentions{}))
	return err
}
