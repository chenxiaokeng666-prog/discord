package events

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestTeamRegistrationAndRankedResults(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "teams.db")
	s, err := Open(ctx, path, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	start := now.Add(time.Hour)
	id, err := s.Create(ctx, Event{Title: "Gaming tournament", Starts: start, Capacity: 3, Kind: Competition}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(ctx, id, "101", now); !errors.Is(err, ErrEvent) {
		t.Fatalf("ordinary registration took a team place: %v", err)
	}
	ids := make([]int64, 3)
	for i, pair := range [][2]string{{"101", "Syntax"}, {"102", "Bit Shift"}, {"103", "Spare Cycles"}} {
		ids[i], err = s.RegisterTeam(ctx, id, pair[0], pair[1], now)
		if err != nil {
			t.Fatal(err)
		}
	}
	if team, err := s.RegisterTeam(ctx, id, "102", "Bit Shift II", now); team != ids[1] || err != nil {
		t.Fatalf("rename after capacity reached: %d, %v", team, err)
	}
	if team, err := s.RegisterTeam(ctx, id, "102", "Bit Shift II", now); team != ids[1] || err != nil {
		t.Fatalf("repeated registration: %d, %v", team, err)
	}
	if _, err := s.RegisterTeam(ctx, id, "102", "syntax", now); !errors.Is(err, ErrTeamName) {
		t.Fatalf("duplicate name accepted: %v", err)
	}
	if _, err := s.RegisterTeam(ctx, id, "104", "Extra team", now); !errors.Is(err, ErrTeamCapacity) {
		t.Fatalf("over-capacity team: %v", err)
	}
	if err := s.RecordScore(ctx, id, ids[0], 100, now); !errors.Is(err, ErrScore) {
		t.Fatalf("early score accepted: %v", err)
	}
	if err := s.WithdrawTeam(ctx, id, "103", now); err != nil {
		t.Fatal(err)
	}
	ids[2], err = s.RegisterTeam(ctx, id, "104", "Extra team", now)
	if err != nil {
		t.Fatal(err)
	}
	upcoming, err := s.Upcoming(ctx, now, Competition)
	if err != nil || len(upcoming) != 1 || upcoming[0].Registered != 3 {
		t.Fatalf("competition discovery: %+v, %v", upcoming, err)
	}
	for i, team := range ids {
		if err := s.RecordScore(ctx, id, team, []int{100, 100, 70}[i], start); err != nil {
			t.Fatal(err)
		}
	}
	ranked, err := s.Leaderboard(ctx, id, 1)
	if err != nil || len(ranked) != 3 || ranked[0].Rank != 1 || ranked[1].Rank != 1 || ranked[2].Rank != 3 {
		t.Fatalf("scores: %+v, %v", ranked, err)
	}
	if err := s.RecordScore(ctx, id, ids[2], 101, start); err != nil {
		t.Fatal(err)
	}
	ranked, err = s.Leaderboard(ctx, id, 1)
	if err != nil || len(ranked) != 3 || ranked[0].ID != ids[2] || ranked[1].Rank != 2 || ranked[2].Rank != 2 {
		t.Fatalf("corrected scores: %+v, %v", ranked, err)
	}
	if err := s.DeleteUser(ctx, "101", start); err != nil {
		t.Fatal(err)
	}
	ranked, err = s.Leaderboard(ctx, id, 1)
	if err != nil || len(ranked) != 2 || ranked[0].ID == ids[0] || ranked[1].ID == ids[0] {
		t.Fatalf("captain data remained after deletion: %+v, %v", ranked, err)
	}
}

func TestUpgradeRetainsWorkshopsAndSerializesTeamCapacity(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "upgrade.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	start := now.Add(time.Hour)
	if _, err := db.Exec(schema + "PRAGMA user_version=1; INSERT INTO guild(id) VALUES ('1');"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO events(title, description, starts_at, capacity) VALUES ('Workshop', '', ?, 1)", start.Unix()); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	a, err := Open(ctx, path, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(ctx, path, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	workshops, err := a.Upcoming(ctx, now, Meetup)
	if err != nil || len(workshops) != 1 || workshops[0].Title != "Workshop" {
		t.Fatalf("legacy events lost: %+v, %v", workshops, err)
	}
	event, err := a.Create(ctx, Event{Title: "One team", Starts: start, Capacity: 1, Kind: Competition}, now)
	if err != nil {
		t.Fatal(err)
	}
	var ready sync.WaitGroup
	out := make(chan error, 2)
	ready.Go(func() { _, err := a.RegisterTeam(ctx, event, "101", "A", now); out <- err })
	ready.Go(func() { _, err := b.RegisterTeam(ctx, event, "102", "B", now); out <- err })
	ready.Wait()
	x, y := <-out, <-out
	if (x != nil || !errors.Is(y, ErrTeamCapacity)) && (y != nil || !errors.Is(x, ErrTeamCapacity)) {
		t.Fatalf("capacity errors: %v, %v", x, y)
	}
	if err := a.Cancel(ctx, event, now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RegisterTeam(ctx, event, "103", "Late", now); !errors.Is(err, ErrClosed) {
		t.Fatalf("registered for cancelled competition: %v", err)
	}
	rows, err := a.Leaderboard(ctx, event, 1)
	if err != nil || len(rows) != 0 {
		t.Fatalf("cancelled leaderboard: %+v, %v", rows, err)
	}
}
