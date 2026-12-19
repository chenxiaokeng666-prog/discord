package directory

import (
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Entry struct {
	Title string   `yaml:"title"`
	URL   string   `yaml:"url"`
	Note  string   `yaml:"note,omitempty"`
	Tags  []string `yaml:"tags,omitempty"`
}

type Directory struct {
	Projects     []Entry `yaml:"projects"`
	Learning     []Entry `yaml:"learning"`
	Competitions []Entry `yaml:"competitions"`
}

func Decode(r io.Reader) (*Directory, error) {
	var out Directory
	decoder := yaml.NewDecoder(io.LimitReader(r, 1<<20))
	decoder.KnownFields(true)
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("expected one community directory document")
	}
	for _, group := range []string{"projects", "learning", "competitions"} {
		for _, entry := range out.entries(group) {
			u, err := url.Parse(entry.URL)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(entry.URL, "<>") ||
				strings.TrimSpace(entry.Title) == "" || len([]rune(entry.Title)) > 100 ||
				len([]rune(entry.Note)) > 160 || len(entry.URL) > 240 {
				return nil, fmt.Errorf("invalid %s directory entry %q", group, entry.Title)
			}
		}
	}
	return &out, nil
}

func (d *Directory) entries(group string) []Entry {
	switch group {
	case "projects":
		return d.Projects
	case "learning":
		return d.Learning
	case "competitions":
		return d.Competitions
	default:
		return nil
	}
}

func (d *Directory) Search(group, query string) []Entry {
	terms := strings.Fields(strings.ToLower(query))
	var results []Entry
	for _, entry := range d.entries(group) {
		haystack := strings.ToLower(entry.Title + " " + entry.Note + " " + strings.Join(entry.Tags, " "))
		if slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(haystack, term) }) {
			continue
		}
		results = append(results, entry)
	}
	return results
}
