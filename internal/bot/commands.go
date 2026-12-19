package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/scoifa/discord-bot/internal/events"
	"github.com/scoifa/discord-bot/internal/githubfeed"
)

func sub(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
}

func option(kind discordgo.ApplicationCommandOptionType, name, description string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: kind, Name: name, Description: description, Required: required}
}

func (b *Bot) commands() []*discordgo.ApplicationCommand {
	const number = discordgo.ApplicationCommandOptionInteger
	const text = discordgo.ApplicationCommandOptionString
	const boolean = discordgo.ApplicationCommandOptionBoolean
	event := option(number, "id", "Event ID listed by /event upcoming", true)
	admin := int64(discordgo.PermissionManageEvents)
	out := []*discordgo.ApplicationCommand{
		{Name: "event", Description: "Find and join student workshops and events", Options: []*discordgo.ApplicationCommandOption{
			sub("upcoming", "List upcoming events"),
			sub("join", "Reserve a seat or join the waitlist", event),
			sub("leave", "Release your seat or leave the waitlist", event),
			sub("status", "Check your registration status", event),
			sub("reminder", "Choose whether to receive a DM before this event", event,
				option(boolean, "enable", "Send one reminder if your seat is confirmed", true)),
			sub("feedback", "Rate an event privately after it starts", event,
				option(number, "rating", "A number from 1 to 5", true)),
		}},
		{Name: "event-admin", Description: "Organize student events", DefaultMemberPermissions: &admin, Options: []*discordgo.ApplicationCommandOption{
			sub("create", "Create an event in the SCOIFA calendar",
				option(text, "title", "Event name (up to 100 characters)", true),
				option(text, "starts", "Local date and time (YYYY-MM-DD HH:MM) or RFC3339 with offset", true),
				option(number, "capacity", "How many seats are available", true),
				option(text, "description", "Short description (up to 250 characters)", false)),
			sub("cancel", "Cancel an upcoming event", event),
			sub("feedback", "View aggregate feedback for an event", event),
		}},
		{Name: "privacy", Description: "Manage your personal data in the community bot", Options: []*discordgo.ApplicationCommandOption{
			sub("delete", "Delete your registrations, reminders and ratings",
				option(boolean, "confirm", "Confirm deletion and release of any reserved seats", true)),
		}},
	}
	if b.github != nil {
		out = append(out, &discordgo.ApplicationCommand{Name: "open-source", Description: "Explore public GitHub projects and contribution opportunities", Options: []*discordgo.ApplicationCommandOption{
			sub("projects", "Browse projects from the community organization"),
			sub("issues", "Find issues labeled good first issue"),
			sub("pulls", "Find active pull requests"),
			sub("release", "Find the latest published release", option(text, "repository", "Repository name in the community organization", true)),
		}})
	}
	if b.directory != nil {
		topic := option(text, "topic", "Optional keyword, topic or required skill", false)
		out = append(out, &discordgo.ApplicationCommand{Name: "discover", Description: "Find projects, learning paths and competitions", Options: []*discordgo.ApplicationCommandOption{
			sub("projects", "Find projects, collaborators and mentorship resources", topic),
			sub("learning", "Find resources and pathways by topic", topic),
			sub("competitions", "Find competitions and recreational opportunities", topic),
		}})
	}
	return out
}

func (b *Bot) command(ctx context.Context, i *discordgo.Interaction) (string, error) {
	d := i.ApplicationCommandData()
	if len(d.Options) != 1 {
		return "Unknown command. Refresh your Discord command list.", nil
	}
	subcommand := d.Options[0]
	spec := commandOptions(b.commands(), d.Name, subcommand.Name)
	if spec == nil {
		return "Unknown command. Refresh your Discord command list.", nil
	}
	opts := make(map[string]*discordgo.ApplicationCommandInteractionDataOption)
	for _, o := range subcommand.Options {
		opts[o.Name] = o
	}
	for _, required := range *spec {
		if value := opts[required.Name]; (value == nil && required.Required) || (value != nil && value.Type != required.Type) {
			return "This command needs updated inputs. Refresh your Discord command list.", nil
		}
	}
	user := i.Member.User.ID
	now := time.Now()
	if d.Name == "privacy" && subcommand.Name == "delete" {
		if !opts["confirm"].BoolValue() {
			return "Set confirm to true to delete your data.", nil
		}
		return "Your event registrations, reminders and ratings were deleted.", b.store.DeleteUser(ctx, user, now)
	}
	var event int64
	if id := opts["id"]; id != nil {
		event = id.IntValue()
	}
	switch d.Name {
	case "discover":
		var topic string
		if o := opts["topic"]; o != nil {
			topic = o.StringValue()
		}
		items := b.directory.Search(subcommand.Name, topic)
		if len(items) == 0 {
			return "No entries match. Try a broader search.", nil
		}
		var lines []string
		for _, entry := range items {
			line := escapeDiscord(entry.Title)
			if entry.Note != "" {
				line += " · " + escapeDiscord(entry.Note)
			}
			line += "\n<" + entry.URL + ">"
			if len([]rune(strings.Join(append(lines, line), "\n\n"))) > 930 {
				break
			}
			lines = append(lines, line)
		}
		msg := strings.Join(lines, "\n\n")
		if len(lines) < len(items) {
			msg += fmt.Sprintf("\n\nShowing %d of %d. Search by topic to narrow the results.", len(lines), len(items))
		}
		return msg, nil
	case "open-source":
		var repo string
		if o := opts["repository"]; o != nil {
			repo = o.StringValue()
		}
		items, err := b.github.Browse(ctx, subcommand.Name, repo)
		if err != nil {
			return "", err
		}
		if len(items) == 0 {
			return "No matching public GitHub results. Check the repository name or try another view.", nil
		}
		var lines []string
		for _, item := range items {
			lines = append(lines, escapeDiscord(item.Title)+"\n<"+item.URL+">")
		}
		return fitMessage(strings.Join(lines, "\n\n")), nil
	case "event":
		switch subcommand.Name {
		case "upcoming":
			list, err := b.store.Upcoming(ctx, now)
			if err != nil {
				return "", err
			}
			if len(list) == 0 {
				return "There are no upcoming events.", nil
			}
			lines := make([]string, 0, len(list))
			for _, e := range list {
				line := fmt.Sprintf("#%d · %s · <t:%d:f> · %d/%d seats · %d waiting",
					e.ID, e.Title, e.Starts.Unix(), e.Registered, e.Capacity, e.Waiting)
				if e.Description != "" {
					line += "\n" + e.Description
				}
				lines = append(lines, line)
			}
			return fitMessage(strings.Join(lines, "\n\n")), nil
		case "join":
			confirmed, err := b.store.Register(ctx, event, user, now)
			if confirmed {
				return "Your seat is confirmed.", err
			}
			return "This event is full. You are on the waitlist.", err
		case "status":
			return b.store.Status(ctx, event, user)
		case "leave":
			return "Your registration was withdrawn.", b.store.Withdraw(ctx, event, user, now)
		case "reminder":
			enabled := opts["enable"].BoolValue()
			err := b.store.SetReminder(ctx, event, user, enabled, now)
			if enabled {
				return "Reminder enabled. The bot will try to DM you within 30 minutes of the start if your seat is confirmed.", err
			}
			return "Reminder turned off.", err
		case "feedback":
			return "Your rating was saved.", b.store.Feedback(ctx, event, user, int(opts["rating"].IntValue()), now)
		}
	case "event-admin":
		if i.Member.Permissions&(discordgo.PermissionManageEvents|discordgo.PermissionAdministrator) == 0 {
			return "Managing events requires the Manage Events permission.", nil
		}
		switch subcommand.Name {
		case "create":
			title, when := opts["title"].StringValue(), opts["starts"].StringValue()
			capacity := opts["capacity"].IntValue()
			if capacity < 1 || capacity > 5000 || strings.TrimSpace(title) == "" || len([]rune(title)) > 100 {
				return "Supply a title of 1–100 characters and a capacity of 1–5,000.", nil
			}
			start, err := parseStart(when, b.zone)
			if err != nil || !start.After(now) {
				return fmt.Sprintf("Enter a future time as YYYY-MM-DD HH:MM (%s), or RFC3339 with an explicit offset.", b.zone), nil
			}
			var description string
			if o := opts["description"]; o != nil {
				description = o.StringValue()
				if len([]rune(description)) > 250 {
					return "Keep the description to 250 characters.", nil
				}
			}
			id, err := b.store.Create(ctx, events.Event{Title: title, Starts: start, Capacity: int(capacity), Description: description}, now)
			return fmt.Sprintf("Event #%d created for <t:%d:f>.", id, start.Unix()), err
		case "cancel":
			return "Event cancelled. It will be marked cancelled for registrants and removed from upcoming events.", b.store.Cancel(ctx, event, now)
		case "feedback":
			count, mean, err := b.store.FeedbackSummary(ctx, event)
			if count == 0 {
				return "This event has no ratings.", err
			}
			return fmt.Sprintf("%d rating(s), %.1f / 5.", count, mean), err
		}
	}
	return "Unknown command. Refresh your Discord command list.", nil
}

func commandOptions(cmds []*discordgo.ApplicationCommand, name, sub string) *[]*discordgo.ApplicationCommandOption {
	for _, cmd := range cmds {
		if cmd.Name == name {
			for _, option := range cmd.Options {
				if option.Name == sub {
					return &option.Options
				}
			}
		}
	}
	return nil
}

func escapeDiscord(s string) string {
	return strings.NewReplacer("\n", " ", "\r", " ", "\x60", "\\\x60", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "\\<", ">", "\\>", "~", "\\~", "|", "\\|").Replace(s)
}

func userError(err error) bool {
	return errors.Is(err, events.ErrEvent) || errors.Is(err, events.ErrClosed) ||
		errors.Is(err, events.ErrUnregistered) || errors.Is(err, events.ErrFeedback) ||
		errors.Is(err, events.ErrReminder) || errors.Is(err, githubfeed.ErrBusy) || errors.Is(err, githubfeed.ErrRepo)
}

func parseStart(s string, zone *time.Location) (time.Time, error) {
	const layout = "2006-01-02 15:04"
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation(layout, s, zone)
	if err != nil || t.Format(layout) != s {
		return time.Time{}, fmt.Errorf("invalid local date or time")
	}
	// On fall-back days the same wall time can occur twice. Require an explicit
	// offset in that case so attendees all see the intended instant.
	_, offset := t.Zone()
	for _, near := range []time.Time{t.Add(-24 * time.Hour), t.Add(24 * time.Hour)} {
		_, other := near.Zone()
		if other != offset && t.Add(time.Duration(offset-other)*time.Second).In(zone).Format(layout) == s {
			return time.Time{}, fmt.Errorf("ambiguous local time")
		}
	}
	return t, nil
}

func fitMessage(s string) string {
	rs := []rune(s)
	if len(rs) > 950 { // A rune can occupy two UTF-16 code units.
		return string(rs[:950]) + "…"
	}
	return s
}
