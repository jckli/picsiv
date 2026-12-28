package dbot

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jckli/picsiv/settings"
	"github.com/jckli/picsiv/utils"

	lru "github.com/hashicorp/golang-lru/v2/expirable"
)

type Config struct {
	Token       string
	DevMode     bool
	DevServerID snowflake.ID
}

type Bot struct {
	Settings *settings.Store
	Client   *bot.Client
	Logger   *slog.Logger
	Version  string
	Cache    utils.LoadCache[*utils.PixivPost]
	Config   Config
}

func New(version string) *Bot {
	devServerID, _ := strconv.Atoi(os.Getenv("DEV_SERVER_ID"))

	logger := slog.Default()
	logger.Info("Starting bot version: " + version)

	return &Bot{
		Client:  nil,
		Logger:  logger,
		Version: version,
		Cache:   utils.LoadCache[*utils.PixivPost]{LRU: lru.NewLRU[string, *utils.PixivPost](300, nil, 30*time.Minute)},
		Config: Config{
			Token:       os.Getenv("TOKEN"),
			DevMode:     os.Getenv("DEV_MODE") == "true",
			DevServerID: snowflake.ID(devServerID),
		},
	}
}

func (b *Bot) Setup(opts ...bot.ConfigOpt) (*bot.Client, error) {
	defaultOpts := []bot.ConfigOpt{
		bot.WithLogger(b.Logger),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentGuilds,
				gateway.IntentGuildMessages,
				gateway.IntentMessageContent,
			),
		),
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds, cache.FlagChannels, cache.FlagRoles, cache.FlagMembers),
			cache.WithMemberCachePolicy(func(m discord.Member) bool { return b.Client != nil && m.User.ID == b.Client.ID() }),
		),
	}

	opts = append(defaultOpts, opts...)

	return disgo.New(b.Config.Token, opts...)
}

func (b *Bot) ReadyEvent(_ *events.Ready) {
	err := b.Client.SetPresence(
		context.TODO(),
		gateway.WithWatchingActivity("for links"),
		gateway.WithOnlineStatus(discord.OnlineStatusOnline),
	)
	if err != nil {
		b.Logger.Error("Error while setting presence: " + err.Error())
	}

	b.Logger.Info("Bot presence set successfully.")
}
