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

func settingsPanel(p settings.Platforms) discord.MessageCreate {
	button := func(name, key string, on bool) discord.ButtonComponent {
		if on {
			return discord.NewSuccessButton(name+" · On", "/settings/"+key+"/off")
		}
		return discord.NewSecondaryButton(name+" · Off", "/settings/"+key+"/on")
	}
	layout := func(name, state string, selected bool) discord.ButtonComponent {
		id := "/settings/gallery/" + state
		if selected {
			return discord.NewSuccessButton("✓ "+name, id).WithDisabled(true)
		}
		return discord.NewSecondaryButton(name, id)
	}
	services := discord.NewContainer(
		discord.NewTextDisplay("## Automatic previews\nChoose which links Picsiv previews across this server."),
		discord.NewActionRow(button("Pixiv", "pixiv", p.Pixiv), button("Twitter / X", "twitter", p.Twitter)),
	).WithAccentColor(0x0096fa)
	gallery := discord.NewContainer(
		discord.NewTextDisplay("## Gallery layout\nChoose how many images appear per page on Pixiv and Twitter / X."),
		discord.NewActionRow(layout("Up to 4 images", "on", p.Gallery), layout("1 image", "off", !p.Gallery)),
		discord.NewTextDisplay("-# Only members with Manage Server or Administrator can change these settings."),
	).WithAccentColor(0x5865f2)
	return discord.NewMessageCreate().WithIsComponentsV2(true).WithComponents(services, gallery)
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
		return e.CreateMessage(settingsPanel(b.Settings.Get(e.GuildID().String())))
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
		update := discord.NewMessageUpdate().WithIsComponentsV2(true).WithComponents(settingsPanel(p).Components...)
		if len(e.Message.Embeds) > 0 {
			update = update.ClearEmbeds()
		}
		return e.UpdateMessage(update)
	})
}
