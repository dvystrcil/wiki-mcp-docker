package mcpsrv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const editPage = `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
author_validated: false
---
# Timeline

Intro line.

## Chronological Sequence

### ~Year +10 — Bounty Incident

Ten.

### ~Year +15 — Inner-City Turf War; Final War Arc

> **Author correction:** eases around Book 6.

## Communications Blackout

Blackout text.
`

func editFixture(t *testing.T) (root, path string) {
	t.Helper()
	root = t.TempDir()
	writeWikiFile(t, root, "fiction/syntheses/turf-war.md", editPage)
	return root, filepath.Join(root, "fiction", "syntheses", "turf-war.md")
}

func callEdit(t *testing.T, sess *mcp.ClientSession, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	b, _ := json.Marshal(args)
	res, err := sess.CallTool(t.Context(), &mcp.CallToolParams{Name: "wiki_edit_section", Arguments: json.RawMessage(b)})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	return res
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// AC1 of #55: the twui chat a458d9f5 rename, done as a section edit. Every
// other byte of the file, frontmatter included, stays as it was.
func TestWikiEditSection_ReplacesOnlyThatSection(t *testing.T) {
	root, path := editFixture(t)
	sess := sessionFor(t, root)
	res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "turf-war",
		"section": "~Year +15 — Inner-City Turf War; Final War Arc",
		"text":    "### ~Year +15 — Inner-City Turf War; Vancouver Final War Arc\n\n> **Author correction:** eases around Book 6.\n"})
	if res.IsError {
		t.Fatalf("edit refused: %s", resultText(res))
	}
	want := strings.Replace(editPage, "### ~Year +15 — Inner-City Turf War; Final War Arc", "### ~Year +15 — Inner-City Turf War; Vancouver Final War Arc", 1)
	if got := readFile(t, path); got != want {
		t.Errorf("file after edit:\n%s\nwant:\n%s", got, want)
	}
}

// The blank line before the next heading survives a text without one, and a
// section with subsections is replaced whole.
func TestWikiEditSection_KeepsSpacingAndTakesSubsections(t *testing.T) {
	root, path := editFixture(t)
	sess := sessionFor(t, root)
	res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "turf-war",
		"section": "## chronological sequence", "text": "## Chronological Sequence\n\nCollapsed.",
		"remove_subsections": []string{"~Year +10 — Bounty Incident", "~Year +15 — Inner-City Turf War; Final War Arc"}})
	if res.IsError {
		t.Fatalf("edit refused: %s", resultText(res))
	}
	want := "---\ntype: synthesis\ndomain: fiction\ntags: [synthesis, timeline]\nauthor_validated: false\n---\n# Timeline\n\nIntro line.\n\n## Chronological Sequence\n\nCollapsed.\n\n## Communications Blackout\n\nBlackout text.\n"
	if got := readFile(t, path); got != want {
		t.Errorf("file after edit:\n%q\nwant:\n%q", got, want)
	}
}

// AC2 of #55: every refusal leaves the file untouched.
func TestWikiEditSection_Refuses(t *testing.T) {
	cases := map[string]map[string]any{
		"missing section":     {"slug": "turf-war", "section": "Nope", "text": "## Nope\n"},
		"no heading in text":  {"slug": "turf-war", "section": "Communications Blackout", "text": "Just text.\n"},
		"heading not first":   {"slug": "turf-war", "section": "Communications Blackout", "text": "Lead.\n## Communications Blackout\n"},
		"level mismatch":      {"slug": "turf-war", "section": "Communications Blackout", "text": "### Communications Blackout\n"},
		"adds a sibling":      {"slug": "turf-war", "section": "Communications Blackout", "text": "## Communications Blackout\n\nX\n\n## Extra\n"},
		"adds a higher level": {"slug": "turf-war", "section": "~Year +10 — Bounty Incident", "text": "### ~Year +10 — Bounty Incident\n\n## Escaped\n"},
		"page does not exist": {"slug": "no-such-page", "section": "A", "text": "## A\n"},
		"ambiguous section":   {"slug": "dup", "section": "Notes", "text": "## Notes\n"},
		"empty section name":  {"slug": "turf-war", "section": " ", "text": "## X\n"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			root, path := editFixture(t)
			writeWikiFile(t, root, "fiction/entities/dup.md", "# Dup\n\n## Notes\n\none\n\n## Notes\n\ntwo\n")
			dup := filepath.Join(root, "fiction", "entities", "dup.md")
			beforeDup := readFile(t, dup)
			sess := sessionFor(t, root)
			args["domain"] = "fiction"
			res := callEdit(t, sess, args)
			if !res.IsError {
				t.Fatalf("accepted: %s", resultText(res))
			}
			if readFile(t, path) != editPage || readFile(t, dup) != beforeDup {
				t.Errorf("refused edit changed a file")
			}
		})
	}
}

// AC3 of #55: the response reports like wiki_write's, so the model still sees
// links it broke and schema problems.
func TestWikiEditSection_ReportsLikeWrite(t *testing.T) {
	root, _ := editFixture(t)
	sess := sessionFor(t, root)
	res := callEdit(t, sess, map[string]any{"domain": "fiction", "slug": "turf-war",
		"section": "Communications Blackout", "text": "## Communications Blackout\n\nSee [[no-such-target]].\n"})
	if res.IsError {
		t.Fatalf("edit refused: %s", resultText(res))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resultText(res)), &out); err != nil {
		t.Fatal(err)
	}
	if out["path"] != "wiki/fiction/syntheses/turf-war.md" {
		t.Errorf("path = %v", out["path"])
	}
	if out["section"] != "Communications Blackout" {
		t.Errorf("section = %v", out["section"])
	}
	d, _ := json.Marshal(out["dangling"])
	if !strings.Contains(string(d), "no-such-target") {
		t.Errorf("dangling = %s, want no-such-target", d)
	}
	for _, k := range []string{"schema_checked", "schema_violations", "bytes", "escaped_table_links"} {
		if _, ok := out[k]; !ok {
			t.Errorf("response lacks %q: %v", k, out)
		}
	}
}
