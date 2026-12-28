package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jckli/picsiv/commands"
	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/settings"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	picsiv := dbot.New(os.Getenv("VERSION"))
	if uri := os.Getenv("MONGODB_URI"); uri != "" {
		store, err := settings.Open(uri)
		if err != nil {
			picsiv.Logger.Error("Could not load server settings from MongoDB. Using defaults.")
		} else {
			picsiv.Settings = store
			picsiv.Logger.Info("Server settings loaded")
			defer store.Close()
		}
	}

	h := commands.CommandHandlers(picsiv)

	client, err := picsiv.Setup(
		bot.WithEventListeners(h),
		bot.WithEventListenerFunc(picsiv.ReadyEvent),
		bot.WithEventListenerFunc(func(e *events.GuildLeave) {
			if picsiv.Settings != nil {
				if err := picsiv.Settings.Remove(e.GuildID.String()); err != nil {
					picsiv.Logger.Error("Failed to remove server settings", "guild", e.GuildID, "error", err)
				}
			}
		}),
		bot.WithEventListenerFunc(func(e *events.MessageCreate) {
			commands.OnMessageCreate(e, picsiv)
		}),
	)

	if err != nil {
		picsiv.Logger.Error("Failed to initialize Discord client", "error", err)
		os.Exit(1)
	}
	picsiv.Client = client

	var guildIDs []snowflake.ID
	if picsiv.Config.DevMode {
		picsiv.Logger.Info(
			fmt.Sprintf(
				"Running in dev mode. Syncing commands to server ID: %s",
				picsiv.Config.DevServerID,
			),
		)
		guildIDs = []snowflake.ID{picsiv.Config.DevServerID}
	} else {
		picsiv.Logger.Info(
			"Running in global mode. Syncing commands globally.",
		)
	}

	err = handler.SyncCommands(client, commands.CommandList, guildIDs)
	if err != nil {
		picsiv.Logger.Error(fmt.Sprintf("Failed to sync commands: %s", err.Error()))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = client.OpenGateway(ctx)
	if err != nil {
		picsiv.Logger.Error("Error while connecting: " + err.Error())
		os.Exit(1)
	}
	defer client.Close(context.TODO())

	picsiv.Logger.Info("Bot is now running.")
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-s
	picsiv.Logger.Info("Shutting down...")
}
