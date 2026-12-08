package mcpsrv

import (
	"encoding/json"
	"strings"
	"testing"
)

// homelab#2855: bible-reconcile reads only fiction pages whose frontmatter
// names their bible section. In twui chat adc7aa1a the model edited the jen
// page twice; the prompt rule to offer the link was in context both times
// and ignored, because nothing in the edit's result pointed at it. Every
// fiction write and edit now reports bible_link, and a missing one says
// what to ask the author.

const jenNoBible = `---
type: entity
domain: fiction
author_validated: false
---
# Jennifer Chan (Jen)

## Identity

Jen.
`

const jenWithBible = `---
type: entity
domain: fiction
bible: "characters.md#Jennifer Chan"
author_validated: false
---
# Jennifer Chan (Jen)

## Identity

Jen.
`

func resultMap(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("result is not JSON: %v: %s", err, text)
	}
	return out
}

func TestBibleLink_EditSectionReportsMissing(t *testing.T) {
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/entities/jen.md", jenNoBible)
	res := callEdit(t, sessionFor(t, root), map[string]any{"domain": "fiction", "slug": "jen", "section": "Identity", "text": "## Identity\n\nJen, black hair.\n"})
	if res.IsError {
		t.Fatalf("edit refused: %s", resultText(res))
	}
	out := resultMap(t, resultText(res))
	if out["bible_link"] != "missing" {
		t.Errorf("bible_link = %v, want missing", out["bible_link"])
	}
	hint, _ := out["bible_link_hint"].(string)
	for _, want := range []string{"ask the author", "story_read", "never guess", "wiki_write"} {
		if !strings.Contains(hint, want) {
			t.Errorf("bible_link_hint lacks %q: %q", want, hint)
		}
	}
}

func TestBibleLink_WriteReportsPresent(t *testing.T) {
	root := t.TempDir()
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "fiction", "type": "entities", "slug": "jen", "body": jenWithBible})
	if res.IsError {
		t.Fatalf("write refused: %s", resultText(res))
	}
	out := resultMap(t, resultText(res))
	if out["bible_link"] != "characters.md#Jennifer Chan" {
		t.Errorf("bible_link = %v, want characters.md#Jennifer Chan", out["bible_link"])
	}
	if _, ok := out["bible_link_hint"]; ok {
		t.Errorf("hint sent for a linked page: %v", out["bible_link_hint"])
	}
}

func TestBibleLink_WriteReportsMissing(t *testing.T) {
	root := t.TempDir()
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "fiction", "type": "entities", "slug": "jen", "body": jenNoBible})
	out := resultMap(t, resultText(res))
	if out["bible_link"] != "missing" || out["bible_link_hint"] == nil {
		t.Errorf("bible_link = %v, hint = %v; want missing + hint", out["bible_link"], out["bible_link_hint"])
	}
}

// Other domains have no story bible: no field, no noise.
func TestBibleLink_OnlyFiction(t *testing.T) {
	root := t.TempDir()
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "one-ring", "type": "entities", "slug": "bree",
		"body": "---\ntype: entity\ndomain: one-ring\n---\n# Bree\n"})
	out := resultMap(t, resultText(res))
	for _, k := range []string{"bible_link", "bible_link_hint"} {
		if _, ok := out[k]; ok {
			t.Errorf("one-ring write reports %s: %v", k, out[k])
		}
	}
}
