package mcpsrv

import (
	"path/filepath"
	"strings"
	"testing"
)

const jenPage = `---
type: entity
domain: fiction
---
# Jen

## Identity

Tom's wife.

### Physical

- **Hair:** Black

### Death

Year +10.

#### Notes

One.

## Open Questions

None.
`

// #55 replay (2026-12-25, qwen4, v0.1.56): the model read "Identity" with
// max_chars 2000, took the cut text for the whole section and sent it back
// with one subsection added. Seven subsections (about 10 KB) were deleted, the
// schema check passed and the author was told "Done".
func TestWikiEditSection_RefusesToLoseSubsections(t *testing.T) {
	cases := map[string]struct {
		text   string
		remove []string
		lost   []string // named in the refusal; nil = accepted
	}{
		"cut read sent back": {"## Identity\n\nTom's wife.\n\n### Voice\n\nLow.\n", nil, []string{"Physical", "Death", "Notes"}},
		"one left out":       {"## Identity\n\nTom's wife.\n\n### Physical\n\n- **Hair:** Black\n", nil, []string{"Death", "Notes"}},
		"nested left out":    {"## Identity\n\n### Physical\n\nx\n\n### Death\n\nYear +10.\n", nil, []string{"Notes"}},
		"renamed in passing": {"## Identity\n\n### Looks\n\nx\n\n### Death\n\n#### Notes\n\nOne.\n", nil, []string{"Physical"}},
		"only some named":    {"## Identity\n\nTom's wife.\n", []string{"Physical"}, []string{"Death", "Notes"}},
		"takes a lost name":  {"## Physical\n\nx\n\n### Death\n\n#### Notes\n\nOne.\n", nil, []string{"Physical"}},
		"all named":          {"## Identity\n\nTom's wife.\n", []string{"physical", "### Death", "Notes"}, nil},
		"all kept, reworded": {"## Identity\n\nWife.\n\n### Voice\n\nLow.\n\n### physical\n\nRed.\n\n### Death\n\n#### Notes\n\nTwo.\n", nil, nil},
		"heading-only text":  {"## Who She Is\n", nil, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeWikiFile(t, root, "fiction/entities/jen.md", jenPage)
			path := filepath.Join(root, "fiction", "entities", "jen.md")
			args := map[string]any{"domain": "fiction", "slug": "jen", "section": "Identity", "text": c.text}
			if c.remove != nil {
				args["remove_subsections"] = c.remove
			}
			res := callEdit(t, sessionFor(t, root), args)
			got := readFile(t, path)
			if c.lost == nil {
				if res.IsError {
					t.Fatalf("refused: %s", resultText(res))
				}
				if got == jenPage {
					t.Errorf("accepted, but the file did not change")
				}
				return
			}
			if !res.IsError {
				t.Fatalf("accepted; file now:\n%s", got)
			}
			if got != jenPage {
				t.Errorf("refused, but the file changed:\n%s", got)
			}
			if want := `"` + strings.Join(c.lost, `", "`) + `"`; !strings.Contains(resultText(res), want) {
				t.Errorf("refusal does not list exactly %s: %s", want, resultText(res))
			}
		})
	}
}

// Two subsections share a name: keeping one of them does not cover the other.
func TestWikiEditSection_LostSubsectionsCountsSharedNames(t *testing.T) {
	root := t.TempDir()
	page := "---\ntype: entity\n---\n# P\n\n## A\n\n### Notes\n\none\n\n### Notes\n\ntwo\n"
	writeWikiFile(t, root, "fiction/entities/p.md", page)
	res := callEdit(t, sessionFor(t, root), map[string]any{"domain": "fiction", "slug": "p", "section": "A", "text": "## A\n\n### Notes\n\none\n"})
	if !res.IsError {
		t.Errorf("dropped the second Notes: %s", resultText(res))
	}
}
