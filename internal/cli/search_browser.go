package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

type searchPage struct {
	result   modrinth.SearchResult
	selected int
}

type searchBrowser struct {
	cmd     *cobra.Command
	request modrinth.SearchOptions
	profile *profiles.Profile
	pages   map[int]*searchPage
	page    *searchPage
	checks  map[string]string
	detail  bool
	scroll  int
	status  string
}

func browseSearch(cmd *cobra.Command, request modrinth.SearchOptions, profile *profiles.Profile) (bool, error) {
	return withTerminalKeys(cmd, func(out *os.File) error {
		browser := searchBrowser{
			cmd: cmd, request: request, profile: profile,
			pages: make(map[int]*searchPage), checks: make(map[string]string),
		}
		if err := browser.run(out); err != nil {
			return err
		}
		if len(browser.page.result.Hits) == 0 && browser.page.result.Offset == 0 {
			printSearch(newDisplay(cmd), browser.page.result, false)
		}
		return nil
	})
}

func (b *searchBrowser) run(out *os.File) error {
	if _, err := fmt.Fprint(out, "\x1b[?1049h\x1b[?25l"); err != nil {
		return err
	}
	defer fmt.Fprint(out, "\x1b[?25h\x1b[?1049l")

	b.status = "Searching Modrinth…"
	if err := b.draw(out); err != nil {
		return err
	}
	if err := b.openPage(b.request.Offset); err != nil {
		return fmt.Errorf("search Modrinth: %w", err)
	}

	if len(b.page.result.Hits) == 0 && b.page.result.Offset == 0 {
		return nil
	}

	reader := newReader(b.cmd)
	for {
		if err := b.draw(out); err != nil {
			return err
		}
		key, err := readTerminalKey(reader)
		if err != nil {
			return fmt.Errorf("read search navigation: %w", err)
		}
		if key == 'q' || key == 3 || key == 4 {
			return nil
		}
		if err := b.navigate(out, key); err != nil {
			return err
		}
	}
}

func (b *searchBrowser) navigate(out *os.File, key int) error {
	if b.detail {
		switch key {
		case keyLeft, 'h', 'b', 8, 127:
			b.detail = false
			b.status = ""
		case keyDown, 'j':
			b.scroll++
		case keyUp, 'k':
			b.scroll = max(0, b.scroll-1)
		}
		return nil
	}

	b.status = ""
	count := len(b.page.result.Hits)
	switch key {
	case keyUp, 'k':
		b.page.selected = max(0, b.page.selected-1)
	case keyDown, 'j':
		b.page.selected = min(max(0, count-1), b.page.selected+1)
	case keyLeft, keyPageUp, 'h', 'p':
		offset := b.page.result.Offset
		return b.turnPage(out, max(0, offset-b.request.Limit))
	case keyRight, keyPageDown, 'l', 'n':
		offset := b.page.result.Offset + b.page.result.Limit
		if count > 0 && offset < b.page.result.TotalHits {
			return b.turnPage(out, offset)
		}
	case '\r', '\n':
		if count > 0 {
			return b.inspect(out)
		}
	}
	return nil
}

func (b *searchBrowser) openPage(offset int) error {
	if page, ok := b.pages[offset]; ok {
		b.page = page
		return nil
	}
	request := b.request
	request.Offset = offset
	if offset == 0 && b.request.Offset%b.request.Limit > 0 {
		request.Limit = b.request.Offset % b.request.Limit
	}
	result, err := client.SearchWithOptions(b.cmd.Context(), request)
	if err != nil {
		return err
	}
	result.Offset, result.Limit = offset, request.Limit
	b.page = &searchPage{result: result}
	b.pages[offset] = b.page
	b.status = ""
	return nil
}

func (b *searchBrowser) turnPage(out *os.File, offset int) error {
	if offset == b.page.result.Offset {
		return nil
	}
	if b.pages[offset] == nil {
		b.status = "Loading results…"
		if err := b.draw(out); err != nil {
			return err
		}
	}
	if err := b.openPage(offset); err != nil {
		b.status = "Could not load results. Use the same key to retry."
		b.debugStatus(err)
	}
	return nil
}

func (b *searchBrowser) hit() modrinth.SearchHit {
	return b.page.result.Hits[b.page.selected]
}

func (b *searchBrowser) inspect(out *os.File) error {
	b.detail, b.scroll = true, 0
	if b.profile == nil {
		return nil
	}
	id := searchHitID(b.hit())
	if b.checks[id] != "" {
		return nil
	}
	b.status = "Checking releases…"
	if err := b.draw(out); err != nil {
		return err
	}
	p := b.profile
	versions, err := client.Versions(b.cmd.Context(), id, p.MinecraftVersion, p.Loader)
	b.status = ""
	if err != nil {
		b.status = "Release check failed. Go back and reopen to retry."
		b.debugStatus(err)
		return nil
	}
	b.checks[id] = searchCompatibility(versions, p.MinecraftVersion, p.Loader)
	return nil
}

func (b *searchBrowser) debugStatus(err error) {
	if boolFlag(b.cmd, "debug") {
		b.status += " " + err.Error()
	}
}

func searchHitID(hit modrinth.SearchHit) string {
	if hit.ProjectID != "" {
		return hit.ProjectID
	}
	return hit.Slug
}

func searchCompatibility(versions []modrinth.Version, game, loader string) string {
	if version, found := modrinth.PreferredVersion(versions, "", game, loader); found {
		channel := version.VersionType
		if channel == "release" {
			channel = "stable"
		}
		return "Preferred " + channel + " release: " + version.VersionNumber
	}
	undetermined := false
	for _, version := range versions {
		if version.Assess(game, loader) == modrinth.Undetermined {
			undetermined = true
		}
	}
	if undetermined {
		return "Release metadata is incomplete"
	}
	return "No matching releases listed"
}

func (b *searchBrowser) profileContext() string {
	if b.profile == nil {
		return "Select a profile to check matching releases"
	}
	p := b.profile
	return fmt.Sprintf("%s · Minecraft %s / %s", p.Name, p.MinecraftVersion, p.Loader)
}

func (b *searchBrowser) searchContext() string {
	parts := []string{fmt.Sprintf("%q", b.request.Query)}
	if b.request.Category != "" {
		parts = append(parts, b.request.Category)
	}
	if b.request.Sort != "" && b.request.Sort != "relevance" {
		parts = append(parts, b.request.Sort)
	}
	if b.request.Game != "" {
		parts = append(parts, b.profileContext())
	}
	return strings.Join(parts, "  /  ")
}
