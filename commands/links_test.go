package commands

import (
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/jckli/picsiv/settings"
)

func TestPreview(t *testing.T) {
	all := settings.Platforms{Pixiv: true, Twitter: true, Instagram: true, TikTok: true}
	for _, tc := range []struct{ input, id, tweetID, url string }{
		{"https://www.pixiv.net/en/artworks/123?x=4", "123", "", ""},
		{"https://x.com/user/status/123?s=secret", "", "123", ""},
		{"https://twitter.com/i/web/status/123/photo/1", "", "123", ""},
		{"https://www.instagram.com/reel/Ab_C-1/?igsh=private", "", "", "https://kkinstagram.com/reel/Ab_C-1/"},
		{"https://vm.tiktok.com/abc1/", "", "", "https://vm.kktiktok.com/abc1/"},
		{"https://www.tiktok.com/@a.b/video/12?token=secret", "", "", "https://www.kktiktok.com/@a.b/video/12"},
		{"<https://x.com/user/status/1> https://instagram.com/p/abc/", "", "", "https://kkinstagram.com/p/abc/"},
		{"https://x.com.evil.org/u/status/1 https://evil.org/?https://instagram.com/p/x", "", "", ""},
		{"https://foo@x.com/u/status/1 https://tiktok.com/@a", "", "", ""},
		{"<https://pixiv.net/artworks/123>", "", "", ""},
	} {
		id, twitterID, url := preview(tc.input, all)
		if id != tc.id || twitterID != tc.tweetID || url != tc.url {
			t.Errorf("%s got %q %q", tc.input, id, url)
		}
		if _, tid, url := preview(tc.input, settings.Platforms{Pixiv: true}); tid != "" || url != "" {
			t.Errorf("enabled by default: %s", url)
		}
	}
	if id, _, _ := preview("https://pixiv.net/artworks/123", settings.Platforms{}); id != "" {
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
