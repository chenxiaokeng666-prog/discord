package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/bwmarrin/discordgo"
	"github.com/scoifa/discord-bot/internal/bot"
	"github.com/scoifa/discord-bot/internal/directory"
	"github.com/scoifa/discord-bot/internal/events"
	"github.com/scoifa/discord-bot/internal/githubfeed"
	"github.com/scoifa/discord-bot/internal/provision"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	guild := flag.String("guild", "", "Discord guild ID")
	path := flag.String("database", "community.db", "private SQLite database path")
	timezone := flag.String("timezone", "Asia/Kolkata", "IANA timezone for event creation")
	githubOrg := flag.String("github-org", "", "optional public GitHub organization for discovery")
	community := flag.String("community", "", "optional YAML community directory")
	register := flag.Bool("register-commands", false, "explicitly register slash commands in the selected guild and exit")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *guild, *path, *timezone, *githubOrg, *community, *register); err != nil {
		slog.Error("bot stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, guild, path, timezone, githubOrg, community string, register bool) error {
	if !provision.Snowflake(guild) || flag.NArg() != 0 {
		return fmt.Errorf("select a guild with --guild")
	}
	token := os.Getenv("SCOIFA_BOT_TOKEN")
	if path := os.Getenv("SCOIFA_BOT_TOKEN_FILE"); path != "" {
		if token != "" {
			return fmt.Errorf("select only one runtime token source")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("could not read the runtime bot token file")
		}
		token = strings.TrimSpace(string(b))
	}
	if token == "" || token == os.Getenv("SCOIFA_PROVISION_TOKEN") {
		return fmt.Errorf("set SCOIFA_BOT_TOKEN to the dedicated runtime bot token")
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return err
	}
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return err
	}
	s.Client.Timeout = 10 * time.Second
	s.MaxRestRetries = 0
	s.ShouldRetryOnRateLimit = false
	s.Identify.Intents = discordgo.IntentsGuilds
	var feed *githubfeed.Feed
	if githubOrg != "" {
		feed, err = githubfeed.New(githubOrg)
		if err != nil {
			return err
		}
	}
	var dir *directory.Directory
	if community != "" {
		f, err := os.Open(community)
		if err != nil {
			return err
		}
		dir, err = directory.Decode(f)
		f.Close()
		if err != nil {
			return err
		}
	}
	if register {
		call, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := bot.New(nil, guild, zone, feed, dir).Register(call, s); err != nil {
			return fmt.Errorf("failed to register slash commands in the selected guild")
		}
		slog.Info("guild slash commands registered", "guild", guild)
		return nil
	}
	syscall.Umask(0077)
	store, err := events.Open(ctx, path, guild)
	if err != nil {
		return err
	}
	defer store.Close()
	service := bot.New(store, guild, zone, feed, dir)
	s.AddHandler(func(session *discordgo.Session, interaction *discordgo.InteractionCreate) {
		service.Handle(ctx, session, interaction)
	})
	if err := s.Open(); err != nil {
		return fmt.Errorf("could not open the Discord gateway")
	}
	defer s.Close()
	defer service.Stop()
	slog.Info("community bot running", "guild", guild, "timezone", zone.String())
	service.Reminders(ctx, s)
	return nil
}
