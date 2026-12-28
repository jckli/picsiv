package commands

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jckli/picsiv/dbot"
)

func galleryEnabled(b *dbot.Bot, id *snowflake.ID) bool {
	return id == nil || b.Settings.Get(id.String()).Gallery
}

func gallery[T any](embed discord.Embed, items []T, grid bool, page int, pattern, label string, imageURL func(T) string) discord.MessageCreate {
	size := 1
	if grid {
		size = 4
	}
	total := (len(items) + size - 1) / size
	page = max(1, min(page, total))
	start := (page - 1) * size
	items = items[start:min(start+size, len(items))]
	embeds := make([]discord.Embed, 1, max(1, len(items)))
	embeds[0] = embed
	for _, item := range items {
		url := imageURL(item)
		if url == "" {
			continue
		}
		if embeds[0].Image == nil {
			embeds[0] = embed.WithImage(url)
		} else {
			embeds = append(embeds, discord.NewEmbed().WithURL(embed.URL).WithImage(url))
		}
	}
	return discord.NewMessageCreate().WithEmbeds(embeds...).WithComponents(pageButtons(pattern, label, page, total)...)
}

func galleryUpdate(msg discord.MessageCreate) discord.MessageUpdate {
	if msg.Components == nil {
		msg.Components = []discord.LayoutComponent{}
	}
	return discord.NewMessageUpdate().WithContent(msg.Content).
		WithEmbeds(msg.Embeds...).WithComponents(msg.Components...).
		WithFiles(msg.Files...).WithAllowedMentions(&discord.AllowedMentions{})
}

func pageButtons(pattern, label string, page, total int) []discord.LayoutComponent {
	if total <= 1 {
		return nil
	}
	row := discord.NewActionRow().AddComponents(
		discord.NewDangerButton("", fmt.Sprintf(pattern, page-1)).
			WithEmoji(discord.ComponentEmoji{Name: "◀"}).
			WithDisabled(page == 1),
		discord.NewSecondaryButton(fmt.Sprintf("%s%d/%d", label, page, total), "counter-"+label).
			WithDisabled(true),
		discord.NewSuccessButton("", fmt.Sprintf(pattern, page+1)).
			WithEmoji(discord.ComponentEmoji{Name: "▶"}).
			WithDisabled(page == total),
	)
	return []discord.LayoutComponent{row}
}
