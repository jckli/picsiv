package commands

import (
	"testing"

	"github.com/disgoorg/disgo/discord"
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

func TestPublicSettingsPanels(t *testing.T) {
	for _, grid := range []bool{true, false} {
		msg := settingsPanel(settings.Platforms{Pixiv: true, Gallery: grid})
		if msg.Flags != discord.MessageFlagIsComponentsV2 || len(msg.Components) != 2 {
			t.Fatal("expected two public panels")
		}
		for i, component := range msg.Components {
			row := component.(discord.ContainerComponent).Components[1].(discord.ActionRowComponent)
			if len(row.Components) != 2 {
				t.Fatal("expected two choices per panel")
			}
			left := row.Components[0].(discord.ButtonComponent)
			right := row.Components[1].(discord.ButtonComponent)
			if i == 0 && (left.CustomID != "/settings/pixiv/off" || right.CustomID != "/settings/twitter/on") {
				t.Fatal("unexpected service controls")
			}
			if i == 1 && (left.Disabled != grid || right.Disabled == grid || left.CustomID != "/settings/gallery/on" || right.CustomID != "/settings/gallery/off") {
				t.Fatal("incorrect gallery selection")
			}
		}
	}
}
