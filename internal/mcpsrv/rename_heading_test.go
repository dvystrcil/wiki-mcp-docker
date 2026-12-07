package mcpsrv

import (
	"path/filepath"
	"strings"
	"testing"
)

// #55 live check (2026-12-07): asked to rename the page title, the model
// saw that the H1 section is the whole page, so wiki_edit_section would
// have meant resending 17 KB; it used wiki_write instead. A `text` that is
// only a heading line now renames the heading and keeps what is under it.
func TestWikiEditSection_HeadingOnlyTextRenames(t *testing.T) {
	cases := []struct{ section, text, oldLine, newLine string }{
		{"Timeline", "# Timeline of the War", "# Timeline\n", "# Timeline of the War\n"},
		{"Timeline", "# Timeline of the War\n\n", "# Timeline\n", "# Timeline of the War\n"},
		{"Communications Blackout", "## Comms Blackout", "## Communications Blackout\n", "## Comms Blackout\n"},
		{"~Year +10 — Bounty Incident", "### Year +10: Bounty", "### ~Year +10 — Bounty Incident\n", "### Year +10: Bounty\n"},
	}
	for _, c := range cases {
		root, path := editFixture(t)
		sess := sessionFor(t, root)
		res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "turf-war", "section": c.section, "text": c.text})
		if res.IsError {
			t.Errorf("%q: refused: %s", c.section, resultText(res))
			continue
		}
		want := strings.Replace(editPage, c.oldLine, c.newLine, 1)
		if got := readFile(t, path); got != want {
			t.Errorf("%q: file changed beyond the heading line:\n%s", c.section, got)
		}
	}
}

// A heading line at the wrong level is still refused, not treated as a rename.
func TestWikiEditSection_HeadingOnlyWrongLevelRefused(t *testing.T) {
	root, path := editFixture(t)
	sess := sessionFor(t, root)
	res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "turf-war", "section": "Timeline", "text": "## Timeline"})
	if !res.IsError {
		t.Fatalf("level-2 text for a level-1 section accepted")
	}
	if got := readFile(t, path); got != editPage {
		t.Errorf("refused rename changed the file")
	}
}

// A heading on the last line with no newline after it stays without one.
func TestWikiEditSection_RenameLastLineKeepsNoNewline(t *testing.T) {
	root := t.TempDir()
	page := "---\ntype: synthesis\n---\n# Top\n\nText.\n\n## Tail"
	writeWikiFile(t, root, "fiction/syntheses/tail.md", page)
	sess := sessionFor(t, root)
	res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "tail", "section": "Tail", "text": "## End"})
	if res.IsError {
		t.Fatalf("refused: %s", resultText(res))
	}
	want := strings.Replace(page, "## Tail", "## End", 1)
	if got := readFile(t, filepath.Join(root, "fiction", "syntheses", "tail.md")); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
