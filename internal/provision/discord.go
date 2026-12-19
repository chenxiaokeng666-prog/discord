package provision

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/bwmarrin/discordgo"
)

type Discord struct{ session *discordgo.Session }

func NewDiscord(token string) (*Discord, error) {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	s.Client.Timeout = 20 * time.Second
	s.MaxRestRetries = 0 // An ambiguous create must never be blindly retried.
	s.ShouldRetryOnRateLimit = false
	return &Discord{session: s}, nil
}

func (d *Discord) request(ctx context.Context, method, url, bucket string, payload, result any) error {
	b, err := d.session.RequestWithBucketID(method, url, payload, bucket,
		discordgo.WithContext(ctx), discordgo.WithAuditLogReason("SCOIFA declarative provisioning"))
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(b, result)
}

func (d *Discord) Snapshot(ctx context.Context, guild string, onboarding bool) (Snapshot, error) {
	var out Snapshot
	roles := discordgo.EndpointGuildRoles(guild)
	channels := discordgo.EndpointGuildChannels(guild)
	if err := d.request(ctx, http.MethodGet, roles, roles, nil, &out.Roles); err != nil {
		return out, fmt.Errorf("list guild roles: %w", err)
	}
	if err := d.request(ctx, http.MethodGet, channels, channels, nil, &out.Channels); err != nil {
		return out, fmt.Errorf("list guild channels: %w", err)
	}
	if onboarding {
		url := discordgo.EndpointGuild(guild) + "/onboarding"
		if err := d.request(ctx, http.MethodGet, url, url, nil, &out.Onboarding); err != nil {
			return out, fmt.Errorf("read guild onboarding: %w", err)
		}
	}
	return out, nil
}

func (d *Discord) ConfigureOnboarding(ctx context.Context, guild string, ids []string) error {
	url := discordgo.EndpointGuild(guild) + "/onboarding"
	return d.request(ctx, http.MethodPut, url, url, map[string]any{"enabled": true, "default_channel_ids": ids}, nil)
}

func (d *Discord) WriteRole(ctx context.Context, guild, id string, r Role) (string, error) {
	var result *discordgo.Role
	var err error
	params := &discordgo.RoleParams{Name: r.Name, Color: &r.Color, Permissions: &r.Permissions}
	options := []discordgo.RequestOption{
		discordgo.WithContext(ctx), discordgo.WithAuditLogReason("SCOIFA declarative provisioning"),
	}
	if id == "" {
		result, err = d.session.GuildRoleCreate(guild, params, options...)
	} else {
		result, err = d.session.GuildRoleEdit(guild, id, params, options...)
	}
	if err != nil {
		return "", err
	}
	if result == nil {
		return "", fmt.Errorf("empty Discord role response")
	}
	return result.ID, nil
}

func (d *Discord) WriteChannel(ctx context.Context, guild, id string, ch Channel, parent string, overwrites []LiveOverwrite) (string, error) {
	data := map[string]any{"name": ch.Name}
	if ch.Type != "category" {
		if parent != "" {
			data["parent_id"] = parent
		} else if id != "" {
			data["parent_id"] = nil
		}
	}
	if ch.Topic != nil {
		data["topic"] = *ch.Topic
	}
	if len(overwrites) > 0 {
		data["permission_overwrites"] = overwrites
	}
	method, url := http.MethodPatch, discordgo.EndpointChannel(id)
	if id == "" {
		method, url = http.MethodPost, discordgo.EndpointGuildChannels(guild)
		data["type"] = channelTypes[ch.Type]
	}
	var result LiveChannel
	err := d.request(ctx, method, url, url, data, &result)
	return result.ID, err
}

func (d *Discord) Reorder(ctx context.Context, guild string, positions []Position) error {
	url := discordgo.EndpointGuildChannels(guild)
	return d.request(ctx, http.MethodPatch, url, url, positions, nil)
}

func Export(guild string, live Snapshot) (Config, error) {
	cfg := Config{Version: 1, Guild: guild}
	roles := map[string]string{guild: Everyone}
	channels := map[string]string{}
	for _, r := range live.Roles {
		if r.Managed || r.ID == guild {
			continue
		}
		key := "role-" + r.ID
		cfg.Roles = append(cfg.Roles, Role{Key: key, ID: r.ID, Name: r.Name, Color: r.Color, Permissions: r.Permissions})
		roles[r.ID] = key
	}
	for _, ch := range live.Channels {
		if ch.Type == 4 {
			channels[ch.ID] = "channel-" + ch.ID
		}
	}
	positions := map[[2]string]map[int]int{}
	for _, ch := range live.Channels {
		kind := exportType(ch.Type)
		group := positionGroup(kind, ch.Parent)
		if positions[group] == nil {
			positions[group] = map[int]int{}
		}
		positions[group][ch.Position]++
	}
	for _, ch := range live.Channels {
		kind := exportType(ch.Type)
		if kind == "" || (ch.Parent != "" && channels[ch.Parent] == "") {
			continue
		}
		out := Channel{Key: "channel-" + ch.ID, ID: ch.ID, Name: ch.Name, Type: kind, Parent: channels[ch.Parent]}
		if ch.Position >= 0 && ch.Position < 500 && positions[positionGroup(kind, ch.Parent)][ch.Position] == 1 {
			out.Position = &ch.Position
		}
		if kind == "text" || kind == "announcement" || kind == "forum" {
			out.Topic = &ch.Topic
		}
		for _, o := range ch.Overwrites {
			if key := roles[o.ID]; o.Type == 0 && key != "" {
				out.Overwrites = append(out.Overwrites, Overwrite{Role: key, Allow: o.Allow, Deny: o.Deny})
			}
		}
		cfg.Channels = append(cfg.Channels, out)
	}
	return cfg, cfg.Validate()
}

func exportType(t int) string {
	for k, n := range channelTypes {
		if n == t {
			return k
		}
	}
	return ""
}

func positionGroup(kind, parent string) [2]string {
	return [2]string{channelGroup(kind), parent}
}
