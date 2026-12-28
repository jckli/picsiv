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
		button("Pixiv", "pixiv", p.Pixiv),
		button("Twitter / X", "twitter", p.Twitter),
		button("Gallery", "gallery", p.Gallery),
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
		embed := discord.NewEmbed().WithTitle("Automatic link previews").
			WithDescription("Choose which links to preview. Gallery shows up to four images per page. Turn it off for one at a time.").
			WithColor(0x0096fa)
		row := settingsRow(b.Settings.Get(e.GuildID().String()))
		return e.CreateMessage(discord.NewMessageCreate().WithEphemeral(true).WithEmbeds(embed).WithComponents(row))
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
				p.Pixiv = on
			case "twitter":
				p.Twitter = on
			case "gallery":
				p.Gallery = on
			}
		})
		if err != nil {
			return e.CreateMessage(privateMessage("Could not save the change. Please try again."))
		}
		return e.UpdateMessage(discord.NewMessageUpdate().WithComponents(settingsRow(p)))
	})
}
