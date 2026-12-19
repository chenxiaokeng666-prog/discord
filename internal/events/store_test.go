package events

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRegistrationAndPrivacy(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "events.db")
	s, err := Open(ctx, file, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	event, err := s.Create(ctx, Event{Title: "Go workshop", Starts: now.Add(20 * time.Minute), Capacity: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	for i, user := range []string{"1", "1", "2", "3"} {
		confirmed, err := s.Register(ctx, event, user, now)
		if err != nil || confirmed != (i < 2) {
			t.Fatalf("register %d: %v, %v", i, confirmed, err)
		}
	}
	if err := s.SetReminder(ctx, event, "2", true, now); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.ClaimReminder(ctx, now); err != nil || found {
		t.Fatalf("waitlisted reminder: %v, %v", found, err)
	}
	if err := s.DeleteUser(ctx, "1", now); err != nil {
		t.Fatal(err)
	}
	if status, err := s.Status(ctx, event, "2"); status != "Your seat is confirmed." || err != nil {
		t.Fatalf("FIFO promotion: %q, %v", status, err)
	}
	r, found, err := s.ClaimReminder(ctx, now)
	if err != nil || !found || r.User != "2" {
		t.Fatalf("opt-in reminder: %+v, %v, %v", r, found, err)
	}
	if _, found, err := s.ClaimReminder(ctx, now); err != nil || found {
		t.Fatalf("duplicate reminder: %v, %v", found, err)
	}
	started := now.Add(time.Hour)
	if err := s.Feedback(ctx, event, "3", 4, started); !errors.Is(err, ErrFeedback) {
		t.Fatalf("waitlisted feedback: %v", err)
	}
	for _, rating := range []int{4, 5} {
		if err := s.Feedback(ctx, event, "2", rating, started); err != nil {
			t.Fatal(err)
		}
	}
	if count, mean, err := s.FeedbackSummary(ctx, event); err != nil || count != 1 || mean != 5 {
		t.Fatalf("feedback: %v, %v, %v", count, mean, err)
	}
	if err := s.DeleteUser(ctx, "2", started); err != nil {
		t.Fatal(err)
	}
	if count, _, err := s.FeedbackSummary(ctx, event); err != nil || count != 0 {
		t.Fatalf("personal feedback remained: %d, %v", count, err)
	}
	if status, err := s.Status(ctx, event, "3"); status != "You are on the waitlist." || err != nil {
		t.Fatalf("post-start promotion: %q, %v", status, err)
	}
	cancel, err := s.Create(ctx, Event{Title: "Cancelled", Starts: now.Add(10 * time.Minute), Capacity: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(ctx, cancel, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(ctx, cancel, "1", now); !errors.Is(err, ErrClosed) {
		t.Fatalf("cancelled registration: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, file, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if upcoming, err := second.Upcoming(ctx, now, Meetup); err != nil || len(upcoming) != 1 || upcoming[0].ID != event || upcoming[0].Waiting != 1 {
		t.Fatalf("persisted events: %+v, %v", upcoming, err)
	}
	if other, err := Open(ctx, file, "2"); err == nil {
		other.Close()
		t.Fatal("database was reusable under another guild")
	}
}

func TestConcurrentCapacityAcrossConnections(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "events.db")
	stores := make([]*Store, 2)
	for i := range stores {
		s, err := Open(ctx, file, "1")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		stores[i] = s
	}
	now := time.Now()
	id, err := stores[0].Create(ctx, Event{Title: "Limited", Starts: now.Add(time.Hour), Capacity: 3}, now)
	if err != nil {
		t.Fatal(err)
	}
	const participants = 20
	var joined sync.WaitGroup
	for i := range participants {
		joined.Go(func() {
			if _, err := stores[i%2].Register(ctx, id, fmt.Sprint(i), now); err != nil {
				t.Error(err)
			}
		})
	}
	joined.Wait()
	list, err := stores[0].Upcoming(ctx, now, Meetup)
	if err != nil || len(list) != 1 || list[0].Registered != 3 || list[0].Waiting != participants-3 {
		t.Fatalf("capacity: %+v, %v", list, err)
	}
}
