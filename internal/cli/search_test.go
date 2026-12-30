package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
)

func TestSearchSinglePage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runExpect(t, "Created", "profile", "create", "test", "--mc", "1.21", "--dir", t.TempDir())
	runExpect(t, "Active profile: test", "profile", "select", "test")
	mockSearchClient(t, func(req *http.Request) (int, string) {
		q := req.URL.Query()
		if req.URL.Path != "/v2/search" || q.Get("limit") != "5" || q.Get("offset") != "3" || !strings.Contains(q.Get("facets"), "categories:optimization") {
			t.Errorf("unexpected request %s", req.URL)
		}
		return 200, `{"hits":[{"slug":"fixture","title":"Fixture","description":"Clean\npreview","follows":0}],"total_hits":20,"offset":3,"limit":5}`
	})
	out, stderr, err := runCommand("mod", "search", "fixture", "--color", "always", "--plain", "--details", "--offset", "3", "--category", "optimization")
	want := "fixture  Fixture\nDescription: Clean\npreview\nFollowers: 0\nShowing 4–4 of 20 results\n"
	if out != want || stderr != "" || err != nil {
		t.Fatalf("stdout=%q stderr=%q error=%v", out, stderr, err)
	}
}

func TestSearchCompatibility(t *testing.T) {
	matching := modrinth.Version{VersionNumber: "2", VersionType: "release", GameVersions: []string{"1.21"}, Loaders: []string{"fabric"}, DatePublished: "2025-02-01", Files: []modrinth.File{{Filename: "fixture.jar"}}}
	older := matching
	older.VersionNumber, older.DatePublished = "1", "2025-01-01"
	beta := matching
	beta.VersionType = "beta"
	mismatch := matching
	mismatch.Loaders = []string{"forge"}
	for _, test := range []struct {
		versions []modrinth.Version
		want     string
	}{
		{[]modrinth.Version{older, matching, beta}, "Preferred stable release: 2"},
		{[]modrinth.Version{beta}, "Preferred beta release: 2"},
		{[]modrinth.Version{{}}, "Release metadata is incomplete"},
		{[]modrinth.Version{mismatch}, "No matching releases listed"},
		{nil, "No matching releases listed"},
	} {
		if got := searchCompatibility(test.versions, "1.21", "fabric"); got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}

func TestSearchScreenText(t *testing.T) {
	if got := fitLine("  幅広\x1b[2J title ", 4); got != "幅~" {
		t.Fatalf("clipped label %q", got)
	}
	if got := strings.Join(appendWrapped(nil, "one two 三四 five", 7), "|"); got != "one two|三四|five" {
		t.Fatalf("wrapped label %q", got)
	}
}

func mockSearchClient(t *testing.T, serve func(*http.Request) (int, string)) {
	t.Helper()
	previous := client
	t.Cleanup(func() { client = previous })
	client = &modrinth.Client{HTTP: &http.Client{Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
		status, body := serve(req)
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
}

func TestSearchSortCompletion(t *testing.T) {
	out, _, err := runCommand("__complete", "mod", "search", "--sort", "up")
	if err != nil || !strings.HasPrefix(out, "updated\n") || strings.Contains(out, "downloads") {
		t.Fatalf("completion=%q error=%v", out, err)
	}
}
