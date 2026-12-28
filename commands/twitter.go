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

func twitterPreview(t *utils.Tweet, nsfw, grid bool, page, quotePage int, quoted bool) discord.MessageCreate {
	if t.Sensitive && !nsfw {
		return discord.NewMessageCreate().WithContent("This post is marked sensitive. Open it in an age-restricted channel.")
	}
	q := t.Quote
	prefix := "/twitter/" + t.ID + "/page/"
	pattern := prefix + "%d:" + strconv.Itoa(quotePage)
	title, label, color := "View post on X", "Post ", 0x1d9bf0
	var toggle discord.LayoutComponent
	if q != nil && !q.Author.Protected && q.Author.Handle != "" && numericPattern.MatchString(q.ID) && q.ID != t.ID && (!q.Sensitive || nsfw) {
		state := fmt.Sprintf("%d:%d", page, quotePage)
		button := discord.NewSecondaryButton("View quoted post", prefix+"q:"+state)
		if quoted {
			button = discord.NewSecondaryButton("Back to original", prefix+state)
			pattern = prefix + "q:" + strconv.Itoa(page) + ":%d"
			t, page = q, quotePage
			title, label, color = "View quoted post on X", "Quote ", 0x15689e
		}
		toggle = discord.NewActionRow(button)
	}
	const limit = 4000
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
	var videos []string
	msg := gallery(embed, t.Media.All, grid, page, pattern, label, func(m utils.TweetMedia) string {
		switch m.Type {
		case "photo":
			if strings.HasPrefix(m.URL, "https://pbs.twimg.com/") {
				return m.URL
			}
		case "video", "gif":
			if strings.HasPrefix(m.URL, "https://video.twimg.com/") && !strings.ContainsAny(m.URL, " \r\n\t<>") {
				videos = append(videos, m.URL)
			}
		}
		return ""
	})
	if toggle != nil {
		msg = msg.AddComponents(toggle)
	}
	if len(videos) > 0 {
		links := strings.Join(videos, "\n")
		if len(links) > 2000 {
			links = "https://fixupx.com/i/status/" + t.ID
		}
		msg = msg.WithContent(links)
	}
	return msg
}

func twitterPage(e *handler.ComponentEvent, b *dbot.Bot) error {
	if e.GuildID() == nil {
		return e.CreateMessage(privateMessage("Server only."))
	}
	p := b.Settings.Get(e.GuildID().String())
	if !p.Twitter {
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
	state, quoted := strings.CutPrefix(e.Vars["page"], "q:")
	main, quote, paired := strings.Cut(state, ":")
	if !paired {
		quote = "1"
	}
	page, err := strconv.Atoi(main)
	quotePage, quoteErr := strconv.Atoi(quote)
	if err != nil || quoteErr != nil || page < 1 || quotePage < 1 {
		return fmt.Errorf("invalid Twitter page")
	}
	msg := twitterPreview(t, channelNSFW(channel, e.Client()), p.Gallery, page, quotePage, quoted)
	_, err = e.UpdateInteractionResponse(galleryUpdate(msg))
	return err
}
