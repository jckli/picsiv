package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/omit"
	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/settings"
)

var settingsCommand = discord.SlashCommandCreate{
	Name:                     "settings",
	Description:              "Choose which links Picsiv previews in this server",
	Contexts:                 []discord.InteractionContextType{discord.InteractionContextTypeGuild},
	DefaultMemberPermissions: omit.NewPtr(discord.PermissionManageGuild),
}

func canManage(m *discord.ResolvedMember) bool {
	return m != nil && (m.Permissions.Has(discord.PermissionManageGuild) || m.Permissions.Has(discord.PermissionAdministrator))
}

func settingsRow(p settings.Platforms) discord.ActionRowComponent {
	button := func(name, key string, on bool) discord.ButtonComponent {
		if on {
			return discord.NewSuccessButton(name+" · On", "/settings/"+key+"/off")
		}
		return discord.NewSecondaryButton(name+" · Off", "/settings/"+key+"/on")
	}
	return discord.NewActionRow(
		button("Pixiv", "pixiv", !p.PixivOff),
		button("Twitter / X", "twitter", p.Twitter),
		button("Instagram", "instagram", p.Instagram),
		button("TikTok", "tiktok", p.TikTok),
	)
}

func privateMessage(text string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(text).WithEphemeral(true)
}

func registerSettings(h *handler.Mux, b *dbot.Bot) {
	h.Command("/settings", func(e *handler.CommandEvent) error {
		if e.GuildID() == nil || !canManage(e.Member()) {
			return e.CreateMessage(privateMessage("Manage Server is required."))
		}
		if b.Settings == nil {
			return e.CreateMessage(privateMessage("Server settings are unavailable. Only Pixiv previews are enabled."))
		}
		const text = "**Automatic link previews**\n" +
			"Enabled social links use third-party services (api.fxtwitter.com, fixupx.com, kkinstagram.com and kktiktok.com). " +
			"They receive the post ID or path without tracking parameters. Wrap a link in < > to skip its preview."
		row := settingsRow(b.Settings.Get(e.GuildID().String()))
		return e.CreateMessage(privateMessage(text).WithComponents(row))
	})
	h.Component("/settings/{platform}/{state}", func(e *handler.ComponentEvent) error {
		if e.GuildID() == nil || !canManage(e.Member()) {
			return e.CreateMessage(privateMessage("Manage Server is required."))
		}
		if b.Settings == nil {
			return e.CreateMessage(privateMessage("Server settings are unavailable."))
		}
		on := e.Vars["state"] == "on"
		p, err := b.Settings.Save(e.GuildID().String(), func(p *settings.Platforms) {
			switch e.Vars["platform"] {
			case "pixiv":
				p.PixivOff = !on
			case "twitter":
				p.Twitter = on
			case "instagram":
				p.Instagram = on
			case "tiktok":
				p.TikTok = on
			}
		})
		if err != nil {
			return e.CreateMessage(privateMessage("Could not save the change. Please try again."))
		}
		return e.UpdateMessage(discord.NewMessageUpdate().WithComponents(settingsRow(p)))
	})
}
