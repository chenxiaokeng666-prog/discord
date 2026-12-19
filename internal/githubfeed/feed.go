package githubfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	organization = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	repository   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	ErrRepo      = errors.New("enter a repository name from the configured GitHub organization")
	ErrBusy      = errors.New("GitHub is rate limited. Please try again later.")
)

type Item struct {
	Title string
	URL   string
}

type cached struct {
	items []Item
	until time.Time
}

type Feed struct {
	org     string
	base    string
	client  *http.Client
	mu      sync.Mutex
	cache   map[string]cached
	blocked time.Time
}

func New(org string) (*Feed, error) {
	if !organization.MatchString(org) {
		return nil, fmt.Errorf("invalid GitHub organization %q", org)
	}
	return &Feed{
		org: org, base: "https://api.github.com", client: &http.Client{Timeout: 5 * time.Second},
		cache: map[string]cached{},
	}, nil
}

type entry struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Tag   string `json:"tag_name"`
	URL   string `json:"html_url"`
}

func (f *Feed) Browse(ctx context.Context, kind, repo string) ([]Item, error) {
	var endpoint string
	switch kind {
	case "projects":
		endpoint = "/orgs/" + f.org + "/repos?type=public&sort=pushed&per_page=5"
	case "issues", "pulls":
		query := "org:" + f.org + " is:public is:open"
		if kind == "issues" {
			query += ` is:issue label:"good first issue"`
		} else {
			query += " is:pr"
		}
		params := url.Values{"q": {query}, "sort": {"updated"}, "per_page": {"5"}}
		endpoint = "/search/issues?" + params.Encode()
	case "release":
		if !repository.MatchString(repo) || repo == "." || repo == ".." {
			return nil, ErrRepo
		}
		endpoint = "/repos/" + f.org + "/" + repo + "/releases/latest"
	default:
		return nil, fmt.Errorf("unknown GitHub view")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if saved := f.cache[endpoint]; now.Before(saved.until) {
		return saved.items, nil
	}
	if now.Before(f.blocked) {
		return nil, ErrBusy
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base+endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "scoifa-discord-bot")
	res, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 1<<20))
	var results []entry
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden:
		f.blocked = now.Add(time.Minute)
		if seconds, err := strconv.ParseInt(res.Header.Get("Retry-After"), 10, 32); err == nil && seconds > 0 {
			f.blocked = now.Add(time.Duration(seconds) * time.Second)
		}
		if reset, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && time.Unix(reset, 0).After(f.blocked) {
			f.blocked = time.Unix(reset, 0)
		}
		return nil, ErrBusy
	case res.StatusCode == http.StatusNotFound && kind == "release":
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub API returned status %d", res.StatusCode)
	case kind == "projects":
		err = decoder.Decode(&results)
	case kind == "release":
		var latest entry
		err = decoder.Decode(&latest)
		results = []entry{latest}
	default:
		var found struct{ Items []entry }
		err = decoder.Decode(&found)
		results = found.Items
	}
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, result := range results {
		link, err := url.Parse(result.URL)
		if err != nil || link.Scheme != "https" || link.Host != "github.com" || link.User != nil ||
			!strings.HasPrefix(strings.ToLower(link.Path), "/"+strings.ToLower(f.org)+"/") {
			continue
		}
		title := result.Title
		if title == "" {
			title = result.Name
		}
		if title == "" {
			title = result.Tag
		}
		items = append(items, Item{Title: title, URL: link.String()})
	}
	if len(f.cache) >= 32 {
		clear(f.cache)
	}
	f.cache[endpoint] = cached{items: items, until: now.Add(5 * time.Minute)}
	return items, nil
}
