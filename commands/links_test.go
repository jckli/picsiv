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
