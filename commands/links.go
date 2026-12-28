package commands

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/settings"
	"github.com/jckli/picsiv/utils"
)

var (
	links     = regexp.MustCompile(`(?i)<?https?://[^\s<>]+`)
	pixivPath = regexp.MustCompile(`^/(?:[a-zA-Z-]+/)?artworks/([0-9]+)$`)
	tweet     = regexp.MustCompile(`^/(?:[a-zA-Z0-9_]+|i/web)/status/([0-9]{1,20})(?:/(?:photo|video)/[0-9]+)?$`)
)

func preview(content string, p settings.Platforms) (pixivID, tweetID string) {
	for _, raw := range links.FindAllString(content, -1) {
		if raw[0] == '<' {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil {
			continue
		}
		path := strings.TrimRight(u.EscapedPath(), "/.,!)]}")
		host := strings.ToLower(u.Host)
		switch host {
		case "pixiv.net", "www.pixiv.net":
			if p.Pixiv {
				if m := pixivPath.FindStringSubmatch(path); m != nil {
					return m[1], ""
				}
			}
		case "x.com", "www.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
			if p.Twitter {
				if m := tweet.FindStringSubmatch(path); m != nil {
					return "", m[1]
				}
			}
		}
	}
	return "", ""
}

func OnMessageCreate(e *events.MessageCreate, b *dbot.Bot) {
	if e.GuildID == nil || e.Message.Author.Bot || e.Message.Author.System || !strings.Contains(e.Message.Content, "://") {
		return
	}
	p := b.Settings.Get(e.GuildID.String())
	if !p.Twitter && !strings.Contains(e.Message.Content, "pixiv.net") {
		return
	}
	id, twitterID := preview(e.Message.Content, p)
	if id == "" && twitterID == "" {
		return
	}
	var msg discord.MessageCreate
	channel, ok := e.Channel()
	if !ok {
		return
	}
	nsfw := channelNSFW(channel, e.Client())
	if twitterID != "" {
		t, err := utils.LookupTweet(twitterID)
		if err != nil {
			b.Logger.Warn("Twitter lookup failed", "id", twitterID, "error", err)
			return
		}
		msg = twitterPreview(t, nsfw, p.Gallery, 1, 1, false)
	} else {
		var err error
		msg, err = BuildPixivPost(id, nsfw, p.Gallery, b)
		if err != nil {
			sendErrorReply(b, fmt.Sprintf("%s\nRequester: %s", err, e.Message.Author.ID.String()))
			return
		}
	}
	msg = msg.WithMessageReferenceByID(e.Message.ID).WithAllowedMentions(&discord.AllowedMentions{})
	reply, err := e.Client().Rest.CreateMessage(e.ChannelID, msg)
	if err != nil {
		b.Logger.Warn("Could not send link preview", "channel", e.ChannelID)
		return
	}
	if b.Settings == nil || !p.HideOriginal || !canReplace(&e.Message, reply) || !canSuppress(channel, e.Client()) {
		return
	}
	update := discord.NewMessageUpdate().WithFlags(e.Message.Flags.Add(discord.MessageFlagSuppressEmbeds))
	if _, err := e.Client().Rest.UpdateMessage(e.ChannelID, e.Message.ID, update); err != nil {
		b.Logger.Warn("Could not hide original preview", "channel", e.ChannelID, "error", err)
	}
}

func canReplace(original, reply *discord.Message) bool {
	return len(reply.Embeds) > 0 && reply.Embeds[0].URL != "" &&
		!original.Flags.Has(discord.MessageFlagSuppressEmbeds) &&
		len(links.FindAllStringIndex(original.Content, 2)) == 1
}

func canSuppress(channel discord.GuildChannel, client *bot.Client) bool {
	member, ok := client.Caches.SelfMember(channel.GuildID())
	if !ok {
		return false
	}
	if thread, ok := channel.(discord.GuildThread); ok {
		if thread.ParentID() == nil {
			return false
		}
		channel, ok = client.Caches.Channel(*thread.ParentID())
		if !ok {
			return false
		}
	}
	return client.Caches.MemberPermissionsInChannel(channel, member).Has(discord.PermissionManageMessages)
}

func channelNSFW(channel discord.GuildMessageChannel, client *bot.Client) bool {
	nsfw := channel.NSFW()
	if thread, ok := channel.(discord.GuildThread); ok && thread.ParentID() != nil {
		gChannel, ok := client.Caches.GuildMessageChannel(*thread.ParentID())
		if ok {
			nsfw = gChannel.NSFW()
		}
	}

	return nsfw
}
