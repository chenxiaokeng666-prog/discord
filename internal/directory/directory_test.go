package directory

import (
	"os"
	"strings"
	"testing"
)

func TestCommunityExampleAndSearch(t *testing.T) {
	example, err := os.Open("../../examples/community.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer example.Close()
	d, err := Decode(example)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Search("projects", "linux mentorship")) != 1 || len(d.Search("learning", "programming")) != 2 {
		t.Fatal("did not find the expected projects and pathways")
	}
	if _, err := Decode(strings.NewReader("projects: [{title: Repo, url: 'http://example.com'}]")); err == nil {
		t.Fatal("accepted a directory entry without HTTPS")
	}
}
