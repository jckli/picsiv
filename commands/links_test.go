package commands

import (
	"strings"
	"testing"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jckli/picsiv/settings"
)

func TestPreview(t *testing.T) {
	all := settings.Platforms{Pixiv: true, Twitter: true}
	for _, tc := range []struct{ input, id, tweetID string }{
		{"https://www.pixiv.net/en/artworks/123?x=4", "123", ""},
		{"https://x.com/user/status/123?s=secret", "", "123"},
		{"https://x.com/chocesque/status/2135061905672946000?WB=test&s=20", "", "2135061905672946000"},
		{"https://twitter.com/i/web/status/123/photo/1", "", "123"},
		{"<https://x.com/user/status/1> https://pixiv.net/artworks/2", "2", ""},
		{"https://x.com.evil.org/u/status/1 https://evil.org/?https://x.com/u/status/2", "", ""},
		{"https://foo@x.com/u/status/1", "", ""},
		{"<https://pixiv.net/artworks/123>", "", ""},
	} {
		id, tid := preview(tc.input, all)
		if id != tc.id || tid != tc.tweetID {
			t.Errorf("%s got %q %q", tc.input, id, tid)
		}
		if _, tid := preview(tc.input, settings.Platforms{Pixiv: true}); tid != "" {
			t.Errorf("enabled by default: %s", tid)
		}
	}
	if id, _ := preview("https://pixiv.net/artworks/123", settings.Platforms{}); id != "" {
		t.Fatal("pixiv disabled")
	}
}

func TestSettingsPermissions(t *testing.T) {
	if canManage(nil) || canManage(&discord.ResolvedMember{}) {
		t.Fatal("allowed unprivileged member")
	}
	for _, perm := range []discord.Permissions{discord.PermissionManageGuild, discord.PermissionAdministrator} {
		if !canManage(&discord.ResolvedMember{Permissions: perm}) {
			t.Fatal("denied manager")
		}
	}
}

func TestPublicSettingsPanel(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		perms := discord.PermissionsNone
		if allowed {
			perms = discord.PermissionManageMessages
		}
		msg := settingsPanel(settings.Platforms{Pixiv: true, Gallery: allowed, HideOriginal: allowed}, &perms)
		if msg.Flags != discord.MessageFlagIsComponentsV2 || len(msg.Components) != 1 {
			t.Fatal("expected public settings card")
		}
		card := msg.Components[0].(discord.ContainerComponent)
		for i, want := range map[int]string{2: "pixiv/off", 3: "twitter/on", 5: "gallery/off", 6: "original/on"} {
			section := card.Components[i].(discord.SectionComponent)
			if i == 5 {
				if !allowed {
					want = "gallery/on"
				}
				if section.Accessory.(discord.ButtonComponent).Style != discord.ButtonStyleSecondary {
					t.Fatal("gallery button should be gray")
				}
			}
			if i == 6 {
				if allowed {
					want = "original/off"
				}
				if strings.Contains(section.Components[0].(discord.TextDisplayComponent).Content, "Unavailable here") == allowed {
					t.Fatal("wrong permission hint")
				}
			}
			if section.Accessory.(discord.ButtonComponent).CustomID != "/settings/"+want {
				t.Fatal("unexpected setting action")
			}
		}
	}
}

func TestCanReplace(t *testing.T) {
	const link = "https://x.com/artist/status/123"
	original := discord.Message{Content: "look " + link}
	reply := discord.Message{Embeds: []discord.Embed{{URL: link}}}
	if !canReplace(&original, &reply) {
		t.Fatal("missing replacement")
	}
	original.Content += " https://example.com"
	if canReplace(&original, &reply) {
		t.Fatal("would hide unrelated preview")
	}
	original.Content = link
	original.Flags = discord.MessageFlagSuppressEmbeds
	if canReplace(&original, &reply) {
		t.Fatal("already suppressed")
	}
	original.Flags = 0
	reply.Embeds[0].URL = ""
	if canReplace(&original, &reply) || canReplace(&original, &discord.Message{}) {
		t.Fatal("no successful preview")
	}
}

func TestSuppressionPermissions(t *testing.T) {
	c := cache.New(cache.WithCaches(cache.FlagRoles, cache.FlagChannels, cache.FlagMembers))
	client := &bot.Client{Caches: c}
	var channel discord.GuildTextChannel
	if err := channel.UnmarshalJSON([]byte(`{"id":"2","guild_id":"1","type":0}`)); err != nil {
		t.Fatal(err)
	}
	var thread discord.GuildThread
	if err := thread.UnmarshalJSON([]byte(`{"id":"3","guild_id":"1","parent_id":"2","type":11}`)); err != nil {
		t.Fatal(err)
	}
	self := discord.User{ID: 4}
	c.SetSelfUser(discord.OAuth2User{User: self})
	c.AddMember(discord.Member{User: self, GuildID: 1, RoleIDs: []snowflake.ID{5}})
	if canSuppress(channel, client) {
		t.Fatal("unexpected permission")
	}
	c.AddRole(discord.Role{ID: 5, GuildID: 1, Permissions: discord.PermissionManageMessages})
	c.AddChannel(channel)
	if !canSuppress(channel, client) || !canSuppress(thread, client) {
		t.Fatal("missing inherited permission")
	}
	if err := channel.UnmarshalJSON([]byte(`{"id":"2","guild_id":"1","type":0,"permission_overwrites":[{"id":"4","type":1,"allow":"0","deny":"8192"}]}`)); err != nil {
		t.Fatal(err)
	}
	c.AddChannel(channel)
	if canSuppress(channel, client) || canSuppress(thread, client) {
		t.Fatal("channel denial ignored")
	}
}
