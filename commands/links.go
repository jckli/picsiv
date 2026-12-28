package commands

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/settings"
)

var (
	links         = regexp.MustCompile(`(?i)<?https?://[^\s<>]+`)
	pixivPath     = regexp.MustCompile(`^/(?:[a-zA-Z-]+/)?artworks/([0-9]+)$`)
	tweet         = regexp.MustCompile(`^/(?:[a-zA-Z0-9_]+|i/web)/status/[0-9]+(?:/(?:photo|video)/[0-9]+)?$`)
	instagramPost = regexp.MustCompile(`^/(?:p|reel|reels|tv)/[a-zA-Z0-9_-]+$`)
	tiktokPost    = regexp.MustCompile(`^/(?:@[a-zA-Z0-9_.]+/(?:video|photo)/[0-9]+|t/[a-zA-Z0-9_-]+)$`)
	shortTikTok   = regexp.MustCompile(`^/[a-zA-Z0-9_-]+$`)
)

// Return one Pixiv artwork ID or a public preview URL. Never forward query strings.
func preview(content string, p settings.Platforms) (string, string) {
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
			if !p.PixivOff {
				if m := pixivPath.FindStringSubmatch(path); m != nil {
					return m[1], ""
				}
			}
		case "x.com", "www.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
			if p.Twitter && tweet.MatchString(path) {
				return "", "https://fixupx.com" + path
			}
		case "instagram.com", "www.instagram.com":
			if p.Instagram && instagramPost.MatchString(path) {
				return "", "https://kkinstagram.com" + path + "/"
			}
		case "tiktok.com", "www.tiktok.com", "m.tiktok.com":
			if p.TikTok && tiktokPost.MatchString(path) {
				return "", "https://www.kktiktok.com" + path
			}
		case "vm.tiktok.com", "vt.tiktok.com":
			if p.TikTok && shortTikTok.MatchString(path) {
				return "", "https://" + host[:2] + ".kktiktok.com" + path + "/"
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
	if !p.Twitter && !p.Instagram && !p.TikTok && !strings.Contains(e.Message.Content, "pixiv.net") {
		return
	}
	id, social := preview(e.Message.Content, p)
	if id == "" && social == "" {
		return
	}
	msg := discord.NewMessageCreate().WithMessageReferenceByID(e.Message.ID).WithAllowedMentions(&discord.AllowedMentions{})
	if social != "" {
		msg = msg.WithContent(social)
	} else {
		channel, ok := e.Channel()
		if !ok {
			return
		}
		nsfw := channel.NSFW()
		if thread, ok := channel.(discord.GuildThread); ok && thread.ParentID() != nil {
			gChannel, ok := e.Client().Caches.GuildMessageChannel(*thread.ParentID())
			if ok {
				nsfw = gChannel.NSFW()
			}
		}

		embed, file, components, buildErr := BuildPixivPost(id, nsfw, b)
		if buildErr != nil {
			sendErrorReply(b, fmt.Sprintf("%s\nRequester: %s", buildErr.Error(), e.Message.Author.ID.String()))
			return
		}

		msg = msg.WithEmbeds(embed)
		if file != nil {
			msg = msg.WithFiles(file)
		}
		if len(components) > 0 {
			msg = msg.WithComponents(components...)
		}
	}
	if _, err := e.Client().Rest.CreateMessage(e.ChannelID, msg); err != nil {
		b.Logger.Warn("Could not send link preview", "channel", e.ChannelID)
	}
}
