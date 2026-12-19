package provision

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const Everyone = "everyone"

type Config struct {
	Version    int         `yaml:"version"`
	Guild      string      `yaml:"guild,omitempty"`
	Roles      []Role      `yaml:"roles,omitempty"`
	Channels   []Channel   `yaml:"channels,omitempty"`
	Onboarding *Onboarding `yaml:"onboarding,omitempty"`
}

type Onboarding struct {
	DefaultChannels []string `yaml:"default_channels"`
}

type Role struct {
	Key         string `yaml:"key"`
	ID          string `yaml:"id,omitempty"`
	Name        string `yaml:"name"`
	Color       int    `yaml:"color"`
	Permissions int64  `yaml:"permissions,omitempty"`
}

type Channel struct {
	Key        string      `yaml:"key"`
	ID         string      `yaml:"id,omitempty"`
	Name       string      `yaml:"name"`
	Type       string      `yaml:"type"`
	Parent     string      `yaml:"parent,omitempty"`
	Topic      *string     `yaml:"topic,omitempty"`
	Position   *int        `yaml:"position,omitempty"`
	Overwrites []Overwrite `yaml:"overwrites,omitempty"`
}

type Overwrite struct {
	Role  string `yaml:"role"`
	Allow int64  `yaml:"allow,omitempty"`
	Deny  int64  `yaml:"deny,omitempty"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

func Snowflake(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == id
}

func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	var cfg Config
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return cfg, fmt.Errorf("expected exactly one YAML document")
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if c.Version != 1 || (c.Guild != "" && !Snowflake(c.Guild)) {
		return fmt.Errorf("expected version 1 and an optional Discord guild ID")
	}
	if c.Guild == "" {
		for _, r := range c.Roles {
			if r.ID != "" {
				return fmt.Errorf("explicit role IDs require a guild in the configuration")
			}
		}
		for _, ch := range c.Channels {
			if ch.ID != "" {
				return fmt.Errorf("explicit channel IDs require a guild in the configuration")
			}
		}
	}
	roles := map[string]bool{Everyone: true}
	channels := map[string]string{}
	ids := map[string]bool{}
	roleNames := map[string]string{}
	for _, r := range c.Roles {
		name := strings.ToLower(r.Name)
		if !keyPattern.MatchString(r.Key) || roles[r.Key] || !validName(r.Name) ||
			name == "@everyone" || nameConflict(roleNames, name, r.ID) || r.Color < 0 || r.Color > 0xffffff ||
			r.Permissions < 0 || (r.ID != "" && (!Snowflake(r.ID) || ids[r.ID] || r.ID == c.Guild)) {
			return fmt.Errorf("invalid or duplicate role %q", r.Key)
		}
		roles[r.Key], roleNames[name] = true, r.ID
		if r.ID != "" {
			ids[r.ID] = true
		}
	}
	names := map[[3]string]string{}
	positions := map[[3]string]bool{}
	for _, ch := range c.Channels {
		name := [3]string{channelGroup(ch.Type), ch.Parent, strings.ToLower(ch.Name)}
		if !keyPattern.MatchString(ch.Key) || channels[ch.Key] != "" || !validName(ch.Name) || nameConflict(names, name, ch.ID) ||
			(ch.ID != "" && (!Snowflake(ch.ID) || ids[ch.ID] || ch.ID == c.Guild)) {
			return fmt.Errorf("invalid or duplicate channel %q", ch.Key)
		}
		switch ch.Type {
		case "category", "voice", "text", "announcement", "forum":
		default:
			return fmt.Errorf("channel %q has unknown type %q", ch.Key, ch.Type)
		}
		if ch.Type == "text" || ch.Type == "announcement" || ch.Type == "forum" {
			if strings.ContainsAny(ch.Name, " \t") || ch.Name != strings.ToLower(ch.Name) {
				return fmt.Errorf("channel %q needs a lowercase name without spaces", ch.Key)
			}
		}
		if ch.Type == "category" && ch.Parent != "" {
			return fmt.Errorf("category %q cannot have a parent", ch.Key)
		}
		if ch.Topic != nil && ((ch.Type != "text" && ch.Type != "announcement" && ch.Type != "forum") || utf8.RuneCountInString(*ch.Topic) > 1024) {
			return fmt.Errorf("channel %q has an invalid topic", ch.Key)
		}
		if ch.Position != nil {
			if *ch.Position < 0 || *ch.Position >= 500 {
				return fmt.Errorf("channel %q position must be between 0 and 499", ch.Key)
			}
			group := channelGroup(ch.Type)
			position := [3]string{group, ch.Parent, strconv.Itoa(*ch.Position)}
			if positions[position] {
				return fmt.Errorf("channel %q has a duplicate sibling position", ch.Key)
			}
			positions[position] = true
		}
		seen := map[string]bool{}
		for _, o := range ch.Overwrites {
			if !roles[o.Role] || seen[o.Role] || o.Allow < 0 || o.Deny < 0 || o.Allow&o.Deny != 0 {
				return fmt.Errorf("channel %q has an invalid overwrite for %q", ch.Key, o.Role)
			}
			seen[o.Role] = true
		}
		channels[ch.Key], names[name] = ch.Type, ch.ID
		if ch.ID != "" {
			ids[ch.ID] = true
		}
	}
	for _, ch := range c.Channels {
		if ch.Parent != "" && channels[ch.Parent] != "category" {
			return fmt.Errorf("channel %q refers to unknown category %q", ch.Key, ch.Parent)
		}
	}
	if c.Onboarding != nil {
		if len(c.Onboarding.DefaultChannels) < 7 {
			return fmt.Errorf("Discord onboarding requires at least seven default channels")
		}
		seen := map[string]bool{}
		for _, key := range c.Onboarding.DefaultChannels {
			if seen[key] || channels[key] == "" || channels[key] == "category" {
				return fmt.Errorf("invalid or duplicate onboarding channel %q", key)
			}
			seen[key] = true
		}
		for _, ch := range c.Channels {
			if !seen[ch.Key] {
				continue
			}
			for _, o := range ch.Overwrites {
				if o.Role == Everyone && o.Deny&1024 != 0 {
					return fmt.Errorf("onboarding channel %q explicitly denies View Channel to everyone", ch.Key)
				}
			}
		}
	}
	return nil
}

func validName(name string) bool {
	return strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0 &&
		utf8.RuneCountInString(name) >= 1 && utf8.RuneCountInString(name) <= 100
}

func nameConflict[K comparable](names map[K]string, key K, id string) bool {
	previous, exists := names[key]
	return exists && (id == "" || previous == "")
}

func channelGroup(kind string) string {
	if kind == "announcement" || kind == "forum" {
		return "text"
	}
	return kind
}
