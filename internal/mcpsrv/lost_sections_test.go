package mcpsrv

import (
	"path/filepath"
	"strings"
	"testing"
)

const jenFront = "---\ntype: entity\ndomain: fiction\n---\n"

// #68: wiki_write replaced a page without comparing it to the old one, so a
// body built from a cut read could delete sections and report success, as
// wiki_edit_section did (#55).
func TestWikiWrite_RefusesToLoseSections(t *testing.T) {
	cases := map[string]struct {
		body   string
		remove []string
		lost   []string // named in the refusal; nil = accepted
	}{
		"cut read sent back":                {jenFront + "# Jen\n\n## Identity\n\nTom's wife.\n", nil, []string{"Physical", "Death", "Notes", "Open Questions"}},
		"one renamed":                       {strings.Replace(jenPage, "## Open Questions", "## Questions", 1), nil, []string{"Open Questions"}},
		"only some named":                   {jenFront + "# Jen\n\n## Identity\n\nx\n", []string{"Physical", "Death"}, []string{"Notes", "Open Questions"}},
		"no headings left":                  {jenFront + "Just prose.\n", nil, []string{"Identity", "Physical", "Death", "Notes", "Open Questions"}},
		"title took a name":                 {strings.Replace(strings.Replace(jenPage, "# Jen\n", "# Open Questions\n", 1), "## Open Questions\n\nNone.\n", "", 1), nil, []string{"Open Questions"}},
		"title dropped, first section kept": {strings.Replace(jenPage, "# Jen\n\n", "", 1), nil, nil},
		"all named":                         {jenFront + "# Jen\n\nMoved to [[tien]].\n", []string{"## Identity", "physical", "Death", "Notes", "Open Questions"}, nil},
		"title renamed":                     {strings.Replace(jenPage, "# Jen\n", "# Jennifer Chan\n", 1), nil, nil},
		"reworded and added":                {strings.Replace(jenPage, "Year +10.\n", "Year +11.\n\n### Voice\n\nLow.\n", 1), nil, nil},
		"levels changed":                    {strings.Replace(jenPage, "### Death", "## Death", 1), nil, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeWikiFile(t, root, "fiction/entities/jen.md", jenPage)
			path := filepath.Join(root, "fiction", "entities", "jen.md")
			args := map[string]any{"domain": "fiction", "type": "entity", "slug": "jen", "body": c.body}
			if c.remove != nil {
				args["remove_sections"] = c.remove
			}
			res := callWriteArgs(t, sessionFor(t, root), args)
			got := readFile(t, path)
			if c.lost == nil {
				if res.IsError {
					t.Fatalf("refused: %s", resultText(res))
				}
				if got != c.body {
					t.Errorf("page after write:\n%s\nwant:\n%s", got, c.body)
				}
				return
			}
			if !res.IsError {
				t.Fatalf("accepted; page now:\n%s", got)
			}
			if got != jenPage {
				t.Errorf("refused, but the page changed:\n%s", got)
			}
			if want := ": \"" + strings.Join(c.lost, `", "`) + "\". "; !strings.Contains(resultText(res), want) {
				t.Errorf("refusal does not list exactly %s: %s", want, resultText(res))
			}
			for _, w := range []string{"nothing written", "wiki_edit_section", "remove_sections"} {
				if !strings.Contains(resultText(res), w) {
					t.Errorf("refusal does not mention %q: %s", w, resultText(res))
				}
			}
		})
	}
}

// A page whose first heading is not a title: losing that heading is a loss.
func TestWikiWrite_LostSectionsCountsFirstNonTitle(t *testing.T) {
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/entities/p.md", jenFront+"## A\n\none\n\n## B\n\ntwo\n")
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "fiction", "type": "entity", "slug": "p", "body": jenFront + "## B\n\ntwo\n"})
	if !res.IsError || !strings.Contains(resultText(res), `: "A". `) {
		t.Errorf("want a refusal naming A: %s", resultText(res))
	}
}

// A "# comment" in the frontmatter is not a heading.
func TestWikiWrite_LostSectionsIgnoresFrontmatterComments(t *testing.T) {
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/entities/p.md", jenFront+"# P\n\n## A\n\none\n")
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "fiction", "type": "entity", "slug": "p",
		"body": "---\ntype: entity\n## A\ndomain: fiction\n---\n# P\n\ntext\n"})
	if !res.IsError {
		t.Errorf("a frontmatter comment stood in for a section: %s", resultText(res))
	}
}

// Campaign pages are written by code (tor-campaign-mcp, the OWUI pipelines),
// which drops the heading of a closed plot thread on purpose.
func TestWikiWrite_CampaignPagesMayDropSections(t *testing.T) {
	root := t.TempDir()
	front := "---\ntype: synthesis\ndomain: one-ring-campaign\n---\n"
	writeWikiFile(t, root, "one-ring-campaign/syntheses/c-plot-threads.md", front+"# C\n\n## Status\n\n### Stolen ledger\n\nx\n")
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "one-ring-campaign", "type": "syntheses", "slug": "c-plot-threads",
		"body": front + "# C\n\n## Status\n\nNone.\n"})
	if res.IsError {
		t.Errorf("refused a code-written campaign page: %s", resultText(res))
	}
}

// The same slug under another type folder is a new file, not an overwrite.
func TestWikiWrite_OtherTypeFolderIsNotAnOverwrite(t *testing.T) {
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/entities/jen.md", jenPage)
	res := callWriteArgs(t, sessionFor(t, root), map[string]any{"domain": "fiction", "type": "concept", "slug": "jen",
		"body": "---\ntype: concept\ndomain: fiction\n---\n# Jen\n\ntext\n"})
	if res.IsError {
		t.Errorf("refused a new page: %s", resultText(res))
	}
	if got := readFile(t, filepath.Join(root, "fiction", "entities", "jen.md")); got != jenPage {
		t.Errorf("the entity page changed")
	}
}
