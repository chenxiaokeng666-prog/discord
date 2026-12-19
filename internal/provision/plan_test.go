package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type mockAPI struct {
	live       Snapshot
	next       int
	calls      int
	failCreate bool
}

func (m *mockAPI) Snapshot(context.Context, string, bool) (Snapshot, error) {
	return m.live, nil
}

func (m *mockAPI) ConfigureOnboarding(_ context.Context, _ string, ids []string) error {
	m.calls++
	m.live.Onboarding.Enabled = true
	m.live.Onboarding.DefaultChannels = ids
	return nil
}

func (m *mockAPI) WriteRole(_ context.Context, _, id string, r Role) (string, error) {
	m.calls++
	if id == "" {
		m.next++
		id = fmt.Sprint(m.next)
	}
	role := LiveRole{ID: id, Name: r.Name, Color: r.Color, Permissions: r.Permissions}
	for i, old := range m.live.Roles {
		if old.ID == id {
			m.live.Roles[i] = role
			return id, nil
		}
	}
	m.live.Roles = append(m.live.Roles, role)
	if m.failCreate {
		return "", errors.New("response lost")
	}
	return id, nil
}

func (m *mockAPI) WriteChannel(_ context.Context, _, id string, ch Channel, parent string, overwrites []LiveOverwrite) (string, error) {
	m.calls++
	if id == "" {
		m.next++
		id = fmt.Sprint(m.next)
	}
	channel := LiveChannel{ID: id, Name: ch.Name, Type: channelTypes[ch.Type], Parent: parent, Overwrites: overwrites}
	if ch.Topic != nil {
		channel.Topic = *ch.Topic
	}
	for i, old := range m.live.Channels {
		if old.ID == id {
			channel.Position = old.Position
			if overwrites == nil {
				channel.Overwrites = old.Overwrites
			}
			m.live.Channels[i] = channel
			return id, nil
		}
	}
	m.live.Channels = append(m.live.Channels, channel)
	if m.failCreate {
		return "", errors.New("response lost")
	}
	return id, nil
}

func (m *mockAPI) Reorder(_ context.Context, _ string, positions []Position) error {
	m.calls++
	for _, p := range positions {
		for i, ch := range m.live.Channels {
			if ch.ID == p.ID {
				m.live.Channels[i].Position = p.Position
			}
		}
	}
	return nil
}

func TestApplyConvergesAndPreservesUnmanagedOverwrites(t *testing.T) {
	topic, pos := "first", 1
	cfg := Config{Version: 1, Roles: []Role{{Key: "team", Name: "Team", Color: 15}},
		Channels: []Channel{
			{Key: "private", Name: "planning", Type: "text", Parent: "group", Position: &pos, Topic: &topic,
				Overwrites: []Overwrite{{Role: Everyone, Deny: 1024}, {Role: "team", Allow: 1024}}},
			{Key: "group", Name: "Group", Type: "category"},
		}}
	api := &mockAPI{next: 10}
	path := filepath.Join(t.TempDir(), "state.json")
	state := State{}
	save := func(s State) error { return SaveState(path, "1", s) }
	reconcile := func(wantMoves bool) {
		t.Helper()
		p, err := MakePlan(cfg, "1", state, api.live)
		if err != nil || (len(p.Operations) > 0) != wantMoves {
			t.Fatalf("plan %+v, err %v", p, err)
		}
		if err := Apply(t.Context(), api, cfg, "1", p.Approval, state, save); err != nil {
			t.Fatal(err)
		}
		state, err = LoadState(path, "1")
		if err != nil {
			t.Fatal(err)
		}
	}
	reconcile(true)
	if api.calls != 4 || api.live.Channels[1].Parent != state["channel/group"].ID {
		t.Fatalf("calls %d, channels %+v", api.calls, api.live.Channels)
	}
	reconcile(false)
	if api.calls != 4 {
		t.Fatal("unchanged apply mutated Discord")
	}
	member := LiveOverwrite{ID: "99", Type: 1, Allow: 1024}
	api.live.Channels[1].Overwrites = append(api.live.Channels[1].Overwrites, member)
	cfg.Channels[0].Overwrites[0].Deny |= 2048
	reconcile(true)
	if last := api.live.Channels[1].Overwrites[2]; last != member {
		t.Fatalf("member overwrite changed: %+v", last)
	}
	cfg.Channels = nil
	reconcile(false)
}

func TestAmbiguousCreateAndCollision(t *testing.T) {
	cfg := Config{Version: 1, Roles: []Role{{Key: "team", Name: "Team"}}}
	api := &mockAPI{next: 10, failCreate: true}
	state := State{}
	save := func(State) error { return nil }
	p, _ := MakePlan(cfg, "1", state, api.live)
	if err := Apply(t.Context(), api, cfg, "1", "stale", state, save); err == nil || api.calls != 0 {
		t.Fatal("stale approval allowed a write")
	}
	if err := Apply(t.Context(), api, cfg, "1", p.Approval, state, save); err == nil || !state["role/team"].Pending {
		t.Fatal("failed create did not remain pending")
	}
	if _, err := MakePlan(cfg, "1", state, api.live); err == nil {
		t.Fatal("pending create was considered safe")
	}
	if _, err := MakePlan(cfg, "1", State{}, api.live); err == nil {
		t.Fatal("unmanaged role silently adopted or duplicated")
	}
	cfg.Guild, cfg.Roles[0].ID = "1", "11"
	p, err := MakePlan(cfg, "1", state, api.live)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), api, cfg, "1", p.Approval, state, save); err != nil || api.calls != 1 {
		t.Fatalf("binding recovery did not resolve without a write: %v", err)
	}
}

func TestValidateRejectsUnsafeInput(t *testing.T) {
	for _, input := range []string{
		"version: 1\nanything: true",
		"version: 1\n---\nversion: 1",
		"version: 1\nchannels: [{key: chat, name: chat, type: text, parent: missing}]",
		"version: 1\nchannels: [{key: chat, name: chat, type: text, overwrites: [{role: everyone, allow: 1, deny: 1}]}]",
		"version: 1\nroles: [{key: team, name: Team, id: '555'}]",
	} {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestExportBindsVisibleResources(t *testing.T) {
	live := Snapshot{
		Roles: []LiveRole{{ID: "1", Name: "@everyone"}, {ID: "2", Name: "Team"}},
		Channels: []LiveChannel{{ID: "3", Name: "Group", Type: 4}, {ID: "4", Name: "chat", Parent: "3",
			Overwrites: []LiveOverwrite{{ID: "2", Allow: 1024}, {ID: "5", Type: 1, Deny: 1024}}}},
	}
	cfg, err := Export("1", live)
	if err != nil {
		t.Fatal(err)
	}
	p, err := MakePlan(cfg, "1", State{}, live)
	if err != nil || len(p.Operations) != 3 {
		t.Fatalf("exported plan %+v, err %v", p, err)
	}
	for _, op := range p.Operations {
		if op.Action != "bind" {
			t.Fatalf("unexpected export action %s", op.Action)
		}
	}
}

func TestOnboardingUsesBoundChannelsAndPreservesPrompts(t *testing.T) {
	cfg := Config{Version: 1, Onboarding: &Onboarding{}}
	for n := range 7 {
		key := fmt.Sprintf("chat-%d", n)
		cfg.Channels = append(cfg.Channels, Channel{Key: key, Name: key, Type: "text"})
		cfg.Onboarding.DefaultChannels = append(cfg.Onboarding.DefaultChannels, key)
	}
	api := &mockAPI{next: 10, live: Snapshot{Onboarding: &LiveOnboarding{}}}
	state := State{}
	p, err := MakePlan(cfg, "1", state, api.live)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), api, cfg, "1", p.Approval, state, func(State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if api.calls != 8 || !api.live.Onboarding.Enabled || api.live.Onboarding.DefaultChannels[0] != state["channel/chat-0"].ID {
		t.Fatalf("onboarding snapshot: %+v", api.live.Onboarding)
	}
	p, err = MakePlan(cfg, "1", state, api.live)
	if err != nil || len(p.Operations) != 0 {
		t.Fatalf("repeat onboarding plan: %+v, %v", p, err)
	}
	api.live.Onboarding.Enabled = false
	api.live.Onboarding.Prompts = []json.RawMessage{json.RawMessage(`{"id":"40"}`)}
	if _, err := MakePlan(cfg, "1", state, api.live); err == nil {
		t.Fatal("enabled previously disabled onboarding with unchecked prompts")
	}
}

func TestAdoptPendingChannelAndReorderExistingSiblings(t *testing.T) {
	first, second := 0, 1
	cfg := Config{Version: 1, Guild: "1", Channels: []Channel{
		{Key: "intro", Name: "intro", Type: "text", Position: &first},
		{Key: "chat", Name: "chat", Type: "text", ID: "9", Position: &second},
	}}
	api := &mockAPI{live: Snapshot{Channels: []LiveChannel{{ID: "9", Name: "chat", Type: 0}}}, next: 10, failCreate: true}
	path := filepath.Join(t.TempDir(), "state.json")
	state := State{}
	save := func(s State) error { return SaveState(path, "1", s) }
	plan, err := MakePlan(cfg, "1", state, api.live)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), api, cfg, "1", plan.Approval, state, save); err == nil {
		t.Fatal("create response should have been lost")
	}
	state, err = LoadState(path, "1")
	if err != nil || !state["channel/intro"].Pending {
		t.Fatalf("missing durable channel binding: %v, %v", state, err)
	}
	if _, err := MakePlan(cfg, "1", state, api.live); err == nil {
		t.Fatal("pending channel should block another create")
	}
	cfg.Channels[0].ID = "11"
	plan, err = MakePlan(cfg, "1", state, api.live)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), api, cfg, "1", plan.Approval, state, save); err != nil {
		t.Fatal(err)
	}
	if api.calls != 2 || len(api.live.Channels) != 2 || api.live.Channels[0].ID != "9" || api.live.Channels[0].Position != 1 {
		t.Fatalf("expected only one create and one reorder on existing resources: %+v", api)
	}
}

func TestBoundStaffCategoryHiddenFromBotStopsPlanning(t *testing.T) {
	cfg := Config{Version: 1, Guild: "1", Channels: []Channel{{Key: "staff", Name: "STAFF", Type: "category", ID: "10"}}}
	state := State{"channel/staff": {ID: "10"}}
	plan, err := MakePlan(cfg, "1", state, Snapshot{})
	if err == nil || !strings.Contains(err.Error(), "inaccessible") || len(plan.Operations) != 0 {
		t.Fatalf("hidden category could be recreated: %+v, %v", plan, err)
	}
	visible := Snapshot{Channels: []LiveChannel{{ID: "10", Name: "STAFF", Type: 4}}}
	plan, err = MakePlan(cfg, "1", state, visible)
	if err != nil || len(plan.Operations) != 0 {
		t.Fatalf("restoring visibility should preserve the binding: %+v, %v", plan, err)
	}
}
