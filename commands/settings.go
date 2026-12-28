package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/settings"
)

var settingsCommand = discord.SlashCommandCreate{
	Name:        "settings",
	Description: "Show this server’s link previews and gallery settings",
	Contexts:    []discord.InteractionContextType{discord.InteractionContextTypeGuild},
}

func canManage(m *discord.ResolvedMember) bool {
	return m != nil && (m.Permissions.Has(discord.PermissionManageGuild) || m.Permissions.Has(discord.PermissionAdministrator))
}

func settingsPanel(p settings.Platforms, permissions *discord.Permissions) discord.MessageCreate {
	row := func(text, key string, on bool, yes, no string) discord.SectionComponent {
		id := "/settings/" + key
		button := discord.NewSecondaryButton(no, id+"/on")
		if on {
			button = discord.NewSuccessButton(yes, id+"/off")
		}
		if key == "gallery" {
			button.Style = discord.ButtonStyleSecondary
		}
		return discord.NewSection(discord.NewTextDisplay(text)).WithAccessory(button)
	}
	original := "**Hide original embed**"
	if permissions == nil || !permissions.Has(discord.PermissionManageMessages) {
		original += "\n-# Unavailable here · Picsiv needs Manage Messages."
	} else {
		original += "\n-# Keeps the sender and link after Picsiv replies."
	}
	panel := discord.NewContainer(
		discord.NewTextDisplay("## Picsiv settings\n-# Server-wide · Manage Server required to edit"),
		discord.NewSmallSeparator(),
		row("**Pixiv**", "pixiv", p.Pixiv, "On", "Off"),
		row("**X/Twitter**", "twitter", p.Twitter, "On", "Off"),
		discord.NewSmallSeparator(),
		row("**Images per page**", "gallery", p.Gallery, "Up to 4", "1 image"),
		row(original, "original", p.HideOriginal, "On", "Off"),
	).WithAccentColor(0x0096fa)
	return discord.NewMessageCreate().WithIsComponentsV2(true).WithComponents(panel)
}

func privateMessage(text string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(text).WithEphemeral(true)
}

func registerSettings(h *handler.Mux, b *dbot.Bot) {
	h.Command("/settings", func(e *handler.CommandEvent) error {
		if e.GuildID() == nil {
			return e.CreateMessage(privateMessage("Open settings in a server."))
		}
		if b.Settings == nil {
			return e.CreateMessage(privateMessage("Server settings are unavailable. Only Pixiv previews are enabled."))
		}
		return e.CreateMessage(settingsPanel(b.Settings.Get(e.GuildID().String()), e.AppPermissions()))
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
			case "original":
				p.HideOriginal = on
			}
		})
		if err != nil {
			return e.CreateMessage(privateMessage("Could not save the change. Please try again."))
		}
		update := discord.NewMessageUpdate().WithIsComponentsV2(true).WithComponents(settingsPanel(p, e.AppPermissions()).Components...)
		if len(e.Message.Embeds) > 0 {
			update = update.ClearEmbeds()
		}
		return e.UpdateMessage(update)
	})
}
