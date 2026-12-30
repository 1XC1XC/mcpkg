package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestUpgradePipelinePTY(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CI", "")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runExpect(t, "Created", "profile", "create", "fixture", "--mc", "1.21", "--dir", t.TempDir())
	runExpect(t, "Active profile", "profile", "select", "fixture")
	var jar bytes.Buffer
	writer := zip.NewWriter(&jar)
	f, err := writer.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(f, `{"id":"fixture","version":"1"}`); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	project := `{"project_type":"mod","id":"fixture-id","slug":"fixture","title":"Fixture"}`
	release := fmt.Sprintf(`{"id":"release-id","project_id":"fixture-id","version_number":"1.0","version_type":"release","game_versions":["1.21"],"loaders":["fabric"],"files":[{"filename":"fixture.jar","url":"https://cdn.modrinth.com/fixture.jar","hashes":{"sha512":"%x"}}]}`, sha512.Sum512(jar.Bytes()))
	var downloads atomic.Int32
	transport := fixtureTransport(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/v2/project/fixture", "/v2/project/fixture-id":
			body = project
		case "/v2/project/fixture-id/version":
			body = "[" + release + "]"
		case "/v2/version/release-id":
			body = release
		case "/v2/project/preview-id":
			body = strings.ReplaceAll(project, "fixture", "preview")
		case "/v2/project/preview-id/version":
			beta := strings.NewReplacer("fixture", "preview", "release-id", "preview-beta", `"release"`, `"beta"`).Replace(release)
			body = "[" + beta + "]"
		case "/fixture.jar":
			downloads.Add(1)
			body = jar.String()
		default:
			return nil, fmt.Errorf("unexpected %s", req.URL)
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	previous, oldTransport := client, http.DefaultTransport
	t.Cleanup(func() { client, http.DefaultTransport = previous, oldTransport })
	client = &modrinth.Client{HTTP: &http.Client{Transport: transport}}
	http.DefaultTransport = transport
	runExpect(t, "Added", "mod", "add", "fixture")
	run := func(answers ...string) string {
		master, slave := openSearchPTY(t)
		for _, answer := range answers {
			if _, err := io.WriteString(master, answer+"\n"); err != nil {
				t.Fatal(err)
			}
		}
		cmd := newRoot()
		cmd.SetIn(slave)
		cmd.SetOut(slave)
		cmd.SetErr(slave)
		cmd.SetArgs([]string{"mod", "upgrade"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(slave, "END"); err != nil {
			t.Fatal(err)
		}
		if err := master.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		buf := make([]byte, 4096)
		for !strings.HasSuffix(out.String(), "END") {
			n, err := master.Read(buf)
			if err != nil {
				t.Fatal(err)
			}
			out.Write(buf[:n])
		}
		return strings.ReplaceAll(out.String(), "\r\n", "\n")
	}
	first := run()
	t.Logf("%q", first)
	if strings.Contains(first, "\x1b[J") || ansiStyle.MatchString(first) {
		t.Fatal(first)
	}
	rest := first
	for _, fragment := range []string{"\n  ⓘ  Queue\n\n    ◌ fixture", "    ○ fixture", "    ⇧ fixture", "    ✚ fixture", "\n  ⓘ  Download\n\n    ✚ fixture", "    ✓ fixture", "100%", "\n  ⓘ  Installation\n\n    ✚ fixture", "→  1.0", "    ✓ fixture", "→  1.0", "\nEND"} {
		_, after, found := strings.Cut(rest, fragment)
		if !found {
			t.Fatalf("missing %q in %q", fragment, rest)
		}
		rest = after
	}
	second := run()
	if !strings.Contains(second, "✓ fixture") || strings.Count(second, "ⓘ") != 1 || downloads.Load() != 1 {
		t.Fatal(second)
	}
	plain := runExpect(t, "Already up to date", "mod", "upgrade", "--no-input")
	if strings.ContainsAny(plain, "\x1b\r") || strings.Contains(plain, "Installation") {
		t.Fatal(plain)
	}

	runExpect(t, "Removed", "mod", "remove", "fixture")
	runExpect(t, "Added", "mod", "add", "fixture")
	p, err := profiles.Load("fixture")
	if err != nil {
		t.Fatal(err)
	}
	p.Registrations = append(p.Registrations, profiles.Registration{ProjectID: "preview-id", Slug: "preview"})
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	mixed := run("n")
	_, final, asked := strings.Cut(mixed, "Include this release? [y/N]")
	if !asked || !strings.Contains(final, "Installation") || !strings.Contains(final, "Deferred preview") || downloads.Load() != 2 {
		t.Fatal(mixed)
	}
	p, err = profiles.Load("fixture")
	if err != nil || p.Index("fixture-id") < 0 || p.Index("preview-id") >= 0 || p.RegistrationIndex("preview-id") < 0 {
		t.Fatalf("profile after decline: %+v / %v", p, err)
	}
}
