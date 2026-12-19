package bot

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/bwmarrin/discordgo"
)

func TestAdminPermissionsEnforcedAtRuntime(t *testing.T) {
	i := &discordgo.Interaction{
		Type:   discordgo.InteractionApplicationCommand,
		Member: &discordgo.Member{User: &discordgo.User{ID: "1"}},
		Data: discordgo.ApplicationCommandInteractionData{Name: "event-admin", Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: "cancel", Type: discordgo.ApplicationCommandOptionSubCommand, Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: "id", Type: discordgo.ApplicationCommandOptionInteger, Value: float64(1)},
			}},
		}},
	}
	var b Bot
	reply, err := b.command(t.Context(), i)
	if reply != "Managing events requires the Manage Events permission." || err != nil {
		t.Fatalf("admin command reply: %q, %v", reply, err)
	}
}

func TestCompetitionScoringRequiresManageEvents(t *testing.T) {
	i := &discordgo.Interaction{
		Type:   discordgo.InteractionApplicationCommand,
		Member: &discordgo.Member{User: &discordgo.User{ID: "1"}},
		Data: discordgo.ApplicationCommandInteractionData{Name: "competition-admin", Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: "score", Type: discordgo.ApplicationCommandOptionSubCommand, Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: "id", Type: discordgo.ApplicationCommandOptionInteger, Value: float64(1)},
				{Name: "team", Type: discordgo.ApplicationCommandOptionInteger, Value: float64(2)},
				{Name: "points", Type: discordgo.ApplicationCommandOptionInteger, Value: float64(100)},
			}},
		}},
	}
	var b Bot
	reply, err := b.command(t.Context(), i)
	if reply != "Managing results requires the Manage Events permission." || err != nil {
		t.Fatalf("competition admin command reply: %q, %v", reply, err)
	}
}

func TestLocalTimeAndExplicitOffset(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	start, err := parseStart("2026-12-19 14:00", kolkata)
	if err != nil || start.UTC().Format(time.RFC3339) != "2026-12-19T08:30:00Z" {
		t.Fatalf("Kolkata start: %s, %v", start, err)
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, date := range []string{"2026-03-08 02:30", "2026-11-01 01:30"} {
		if start, err := parseStart(date, zone); err == nil {
			t.Fatalf("accepted ambiguous or missing local time: %s", start)
		}
	}
	if _, err := parseStart("2026-11-01T01:30:00-04:00", zone); err != nil {
		t.Fatal(err)
	}
}
