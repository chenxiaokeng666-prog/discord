package provision

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type LiveRole struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       int    `json:"color"`
	Permissions int64  `json:"permissions,string"`
	Managed     bool   `json:"managed"`
}

type LiveOverwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow int64  `json:"allow,string"`
	Deny  int64  `json:"deny,string"`
}

type LiveChannel struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Type       int             `json:"type"`
	Parent     string          `json:"parent_id"`
	Topic      string          `json:"topic"`
	Position   int             `json:"position"`
	Overwrites []LiveOverwrite `json:"permission_overwrites"`
}

type LiveOnboarding struct {
	Enabled         bool              `json:"enabled"`
	DefaultChannels []string          `json:"default_channel_ids"`
	Prompts         []json.RawMessage `json:"prompts"`
	Mode            int               `json:"mode"`
}

type Snapshot struct {
	Roles      []LiveRole
	Channels   []LiveChannel
	Onboarding *LiveOnboarding
}

type Operation struct {
	Action  string `json:"action"`
	Key     string `json:"key"`
	ID      string `json:"id,omitempty"`
	Before  any    `json:"before,omitempty"`
	Desired any    `json:"desired,omitempty"`
}

type Plan struct {
	Guild      string      `json:"guild"`
	Operations []Operation `json:"operations"`
	Approval   string      `json:"approval,omitempty"`
}

var channelTypes = map[string]int{"text": 0, "voice": 2, "category": 4, "announcement": 5, "forum": 15}

func sameChannelGroup(a, b int) bool {
	left, right := exportType(a), exportType(b)
	return a == b || (left != "" && right != "" && channelGroup(left) == channelGroup(right))
}

func compareOverwrite(a, b LiveOverwrite) int {
	return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.ID, b.ID))
}

func MakePlan(cfg Config, guild string, state State, live Snapshot) (Plan, error) {
	p := Plan{Guild: guild, Operations: []Operation{}}
	if !Snowflake(guild) || (cfg.Guild != "" && cfg.Guild != guild) {
		return p, fmt.Errorf("configuration targets a different guild")
	}
	if err := cfg.Validate(); err != nil {
		return p, err
	}
	owners := map[string]string{}
	for key, b := range state {
		if b.ID != "" {
			owners[b.ID] = key
		}
	}
	resolve := func(key, explicit string) (string, error) {
		b := state[key]
		if b.Pending && explicit == "" {
			return "", fmt.Errorf("%s has an ambiguous create; verify Discord and supply its explicit ID before continuing", key)
		}
		if explicit != "" && b.ID != "" && b.ID != explicit {
			return "", fmt.Errorf("%s explicit ID differs from its state binding", key)
		}
		id := cmp.Or(explicit, b.ID)
		if owner := owners[id]; id != "" {
			if owner != "" && owner != key {
				return "", fmt.Errorf("%s is already bound to %s", id, owner)
			}
			owners[id] = key
		}
		return id, nil
	}
	roleIDs := map[string]string{Everyone: guild}
	for _, r := range cfg.Roles {
		key := "role/" + r.Key
		id, err := resolve(key, r.ID)
		if err != nil {
			return p, err
		}
		roleIDs[r.Key] = id
		at := slices.IndexFunc(live.Roles, func(v LiveRole) bool { return v.ID == id })
		if id == "" {
			if slices.ContainsFunc(live.Roles, func(v LiveRole) bool { return strings.EqualFold(v.Name, r.Name) }) {
				return p, fmt.Errorf("%s matches an existing role name; inspect it and set an explicit ID to adopt it", key)
			}
			p.Operations = append(p.Operations, Operation{Action: "create-role", Key: key, Desired: r})
			continue
		}
		if at < 0 || live.Roles[at].Managed || id == guild {
			return p, fmt.Errorf("%s is missing or cannot be managed", key)
		}
		if state[key].ID != id {
			p.Operations = append(p.Operations, Operation{Action: "bind", Key: key, ID: id})
		}
		old := live.Roles[at]
		if old.Name != r.Name || old.Color != r.Color || old.Permissions != r.Permissions {
			p.Operations = append(p.Operations, Operation{Action: "update-role", Key: key, ID: id, Before: old, Desired: r})
		}
	}
	channels := slices.Clone(cfg.Channels)
	slices.SortStableFunc(channels, func(a, b Channel) int {
		switch {
		case a.Type == b.Type:
			return 0
		case a.Type == "category":
			return -1
		case b.Type == "category":
			return 1
		default:
			return 0
		}
	})
	channelIDs := map[string]string{}
	var moves []Operation
	for _, ch := range channels {
		key := "channel/" + ch.Key
		id, err := resolve(key, ch.ID)
		if err != nil {
			return p, err
		}
		channelIDs[ch.Key] = id
		parent := channelIDs[ch.Parent]
		parentKnown := parent != "" || ch.Parent == ""
		at := slices.IndexFunc(live.Channels, func(v LiveChannel) bool { return v.ID == id })
		if id == "" {
			if parentKnown && slices.ContainsFunc(live.Channels, func(v LiveChannel) bool {
				return v.Parent == parent && sameChannelGroup(v.Type, channelTypes[ch.Type]) && strings.EqualFold(v.Name, ch.Name)
			}) {
				return p, fmt.Errorf("%s matches an existing channel name; inspect it and set an explicit ID to adopt it", key)
			}
			p.Operations = append(p.Operations, Operation{Action: "create-channel", Key: key, Desired: ch})
		} else {
			if at < 0 || live.Channels[at].Type != channelTypes[ch.Type] {
				return p, fmt.Errorf("%s is missing, inaccessible or has a different type", key)
			}
			if state[key].ID != id {
				p.Operations = append(p.Operations, Operation{Action: "bind", Key: key, ID: id})
			}
			old := live.Channels[at]
			if old.Name != ch.Name || !parentKnown || old.Parent != parent ||
				(ch.Topic != nil && old.Topic != *ch.Topic) ||
				overwriteDrift(ch.Overwrites, roleIDs, old.Overwrites) {
				p.Operations = append(p.Operations, Operation{Action: "update-channel", Key: key, ID: id, Before: old, Desired: ch})
			}
		}
		if ch.Position != nil && (at < 0 || live.Channels[at].Position != *ch.Position || live.Channels[at].Parent != parent || !parentKnown) {
			var before any
			if at >= 0 {
				before = live.Channels[at].Position
			}
			moves = append(moves, Operation{Action: "position", Key: key, ID: id, Before: before, Desired: *ch.Position})
		}
	}
	if len(moves) > 0 {
		// Discord shifts siblings during positioning. Submit all desired positions
		// together, including the positions that originally matched.
		for _, ch := range channels {
			if ch.Position != nil && !slices.ContainsFunc(moves, func(op Operation) bool { return op.Key == "channel/"+ch.Key }) {
				moves = append(moves, Operation{Action: "position", Key: "channel/" + ch.Key, ID: channelIDs[ch.Key], Before: *ch.Position, Desired: *ch.Position})
			}
		}
		p.Operations = append(p.Operations, moves...)
	}
	if cfg.Onboarding != nil {
		old := live.Onboarding
		if old == nil {
			return p, fmt.Errorf("Discord onboarding state is unavailable")
		}
		if !old.Enabled && len(old.Prompts) != 0 {
			return p, fmt.Errorf("onboarding has existing prompts; review and enable it in Discord before managing defaults")
		}
		var desired []string
		for _, key := range cfg.Onboarding.DefaultChannels {
			desired = append(desired, channelIDs[key])
		}
		if !old.Enabled || !slices.Equal(desired, old.DefaultChannels) {
			p.Operations = append(p.Operations, Operation{Action: "onboarding", Key: "onboarding",
				Before: old, Desired: cfg.Onboarding})
		}
	}
	// Include current guild state so an approval cannot silently survive drift
	// affecting sibling positions or previously observed resources.
	live.Roles = slices.Clone(live.Roles)
	live.Channels = slices.Clone(live.Channels)
	slices.SortFunc(live.Roles, func(a, b LiveRole) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(live.Channels, func(a, b LiveChannel) int { return cmp.Compare(a.ID, b.ID) })
	for i := range live.Channels {
		live.Channels[i].Overwrites = slices.Clone(live.Channels[i].Overwrites)
		slices.SortFunc(live.Channels[i].Overwrites, compareOverwrite)
	}
	for i, op := range p.Operations {
		if before, ok := op.Before.(LiveChannel); ok {
			before.Overwrites = slices.Clone(before.Overwrites)
			slices.SortFunc(before.Overwrites, compareOverwrite)
			p.Operations[i].Before = before
		}
	}
	b, err := json.Marshal([]any{cfg, state, live, p})
	if err != nil {
		return p, err
	}
	p.Approval = fmt.Sprintf("%x", sha256.Sum256(b))
	return p, nil
}

func overwriteDrift(desired []Overwrite, roles map[string]string, existing []LiveOverwrite) bool {
	for _, o := range desired {
		want := LiveOverwrite{ID: roles[o.Role], Allow: o.Allow, Deny: o.Deny}
		if !slices.Contains(existing, want) {
			return true
		}
	}
	return false
}

func mergeOverwrites(desired []Overwrite, roles map[string]string, existing []LiveOverwrite) []LiveOverwrite {
	out := slices.Clone(existing)
	for _, o := range desired {
		want := LiveOverwrite{ID: roles[o.Role], Allow: o.Allow, Deny: o.Deny}
		at := slices.IndexFunc(out, func(v LiveOverwrite) bool { return v.ID == want.ID && v.Type == 0 })
		if at >= 0 {
			out[at] = want
		} else {
			out = append(out, want)
		}
	}
	return out
}

type Position struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
}

type API interface {
	Snapshot(context.Context, string, bool) (Snapshot, error)
	ConfigureOnboarding(context.Context, string, []string) error
	WriteRole(context.Context, string, string, Role) (string, error)
	WriteChannel(context.Context, string, string, Channel, string, []LiveOverwrite) (string, error)
	Reorder(context.Context, string, []Position) error
}

// Apply accepts only a newly computed and reviewed plan, under the state lock.
func Apply(ctx context.Context, api API, cfg Config, guild, approval string, state State, save func(State) error) error {
	live, err := api.Snapshot(ctx, guild, cfg.Onboarding != nil)
	if err != nil {
		return err
	}
	p, err := MakePlan(cfg, guild, state, live)
	if err != nil {
		return err
	}
	if p.Approval != approval {
		return fmt.Errorf("plan changed or lacks approval; review a new plan before applying")
	}
	positions := []Position{}
	roleIDs := map[string]string{Everyone: guild}
	for _, r := range cfg.Roles {
		roleIDs[r.Key] = cmp.Or(r.ID, state["role/"+r.Key].ID)
	}
	for _, op := range p.Operations {
		if err := ctx.Err(); err != nil {
			return err
		}
		if op.Action == "position" {
			positions = append(positions, Position{state[op.Key].ID, op.Desired.(int)})
			continue
		}
		if op.Action == "onboarding" {
			continue
		}
		id := op.ID
		if strings.HasPrefix(op.Action, "create-") {
			state[op.Key] = Binding{Pending: true}
			if err := save(state); err != nil {
				return fmt.Errorf("record pending create for %s: %w", op.Key, err)
			}
		}
		switch desired := op.Desired.(type) {
		case Role:
			id, err = api.WriteRole(ctx, guild, id, desired)
			roleIDs[desired.Key] = id
		case Channel:
			parent := state["channel/"+desired.Parent].ID
			var before []LiveOverwrite
			if old, ok := op.Before.(LiveChannel); ok {
				before = old.Overwrites
			}
			var overwrites []LiveOverwrite
			if overwriteDrift(desired.Overwrites, roleIDs, before) {
				overwrites = mergeOverwrites(desired.Overwrites, roleIDs, before)
			}
			id, err = api.WriteChannel(ctx, guild, id, desired, parent, overwrites)
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", op.Action, op.Key, err)
		}
		if !Snowflake(id) || (op.ID != "" && op.ID != id) {
			return fmt.Errorf("%s %s returned unexpected Discord ID", op.Action, op.Key)
		}
		if state[op.Key] != (Binding{ID: id}) {
			state[op.Key] = Binding{ID: id}
			if err := save(state); err != nil {
				return fmt.Errorf("save binding for %s: %w", op.Key, err)
			}
		}
	}
	if len(positions) > 0 {
		if err := api.Reorder(ctx, guild, positions); err != nil {
			return err
		}
	}
	for _, op := range p.Operations {
		if op.Action != "onboarding" {
			continue
		}
		var ids []string
		for _, key := range cfg.Onboarding.DefaultChannels {
			ids = append(ids, state["channel/"+key].ID)
		}
		if err := api.ConfigureOnboarding(ctx, guild, ids); err != nil {
			return err
		}
	}
	if len(p.Operations) == 0 {
		return nil
	}
	live, err = api.Snapshot(ctx, guild, cfg.Onboarding != nil)
	if err != nil {
		return fmt.Errorf("verify applied plan: %w", err)
	}
	remaining, err := MakePlan(cfg, guild, state, live)
	if err != nil {
		return fmt.Errorf("verify applied plan: %w", err)
	}
	if len(remaining.Operations) > 0 {
		return fmt.Errorf("Discord did not converge; review a fresh diff")
	}
	return nil
}
