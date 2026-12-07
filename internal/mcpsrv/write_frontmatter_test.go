package mcpsrv

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

const fmOld = `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
created: 2026-07-17
updated: 2026-12-06
author_validated: false
---
# Timeline

Body.
`

// llm-wiki 590f42d: a wiki_write that only renamed the H1 came back with
// the frontmatter sorted, a value quoted and a blank line before the title,
// because the model rebuilt the frontmatter from wiki_lookup's JSON map.
// wiki_write now keeps the old block's order and spelling and changes only
// the values that differ.
func TestWikiWrite_KeepsFrontmatterLayout(t *testing.T) {
	cases := []struct {
		name, body, want string
		kept             bool
	}{
		{"reordered, one value changed, blank line", `---
author_validated: "false"
created: 2026-07-17
domain: fiction
tags: [synthesis, timeline]
type: synthesis
updated: 2026-12-07
---

# Timeline Two

Body.
`, `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
created: 2026-07-17
updated: 2026-12-07
author_validated: false
---
# Timeline Two

Body.
`, true},
		{"null key the old page lacks is dropped", `---
aliases: null
type: synthesis
domain: fiction
tags: [synthesis, timeline]
created: 2026-07-17
updated: 2026-12-06
author_validated: false
---
# Timeline

Body.
`, fmOld, true},
		{"removed key goes, new key is appended", `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
created: 2026-07-17
updated: 2026-12-06
sources: [book-1]
---
# Timeline

Body.
`, `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
created: 2026-07-17
updated: 2026-12-06
sources: [book-1]
---
# Timeline

Body.
`, true},
		{"block list in the new frontmatter: written as given", `---
type: synthesis
tags:
  - synthesis
---
# T
`, `---
type: synthesis
tags:
  - synthesis
---
# T
`, false},
		{"continued plain value in the new frontmatter: written as given", `---
type: synthesis
summary: a long line that YAML
  continues: on the next line
---
# T
`, `---
type: synthesis
summary: a long line that YAML
  continues: on the next line
---
# T
`, false},
		{"comment line in the new frontmatter: written as given", "---\ntype: synthesis\n# note: keep\n---\n# T\n",
			"---\ntype: synthesis\n# note: keep\n---\n# T\n", false},
		{"list-item line in the new frontmatter: written as given", "---\ntype: synthesis\n- odd: item\n---\n# T\n",
			"---\ntype: synthesis\n- odd: item\n---\n# T\n", false},
		{"no frontmatter in the new body: written as given", "# Bare\n", "# Bare\n", false},
	}
	for _, c := range cases {
		root := t.TempDir()
		writeWikiFile(t, root, "fiction/syntheses/turf.md", fmOld)
		sess := sessionFor(t, root)
		res := callWriteArgs(t, sess, map[string]any{"domain": "fiction", "type": "synthesis", "slug": "turf", "body": c.body})
		if res.IsError {
			t.Errorf("%s: refused: %s", c.name, resultText(res))
			continue
		}
		if got := readFile(t, filepath.Join(root, "fiction", "syntheses", "turf.md")); got != c.want {
			t.Errorf("%s: file =\n%s\nwant\n%s", c.name, got, c.want)
		}
		var out map[string]any
		_ = json.Unmarshal([]byte(resultText(res)), &out)
		if out["frontmatter_layout_kept"] != c.kept {
			t.Errorf("%s: frontmatter_layout_kept = %v, want %v", c.name, out["frontmatter_layout_kept"], c.kept)
		}
	}
}

// A new page has no layout to keep.
func TestWikiWrite_NewPageWrittenAsGiven(t *testing.T) {
	root := t.TempDir()
	sess := sessionFor(t, root)
	body := "---\ndomain: fiction\ntype: synthesis\n---\n\n# New\n"
	res := callWriteArgs(t, sess, map[string]any{"domain": "fiction", "type": "syntheses", "slug": "fresh", "body": body})
	if res.IsError {
		t.Fatalf("refused: %s", resultText(res))
	}
	if got := readFile(t, filepath.Join(root, "fiction", "syntheses", "fresh.md")); got != body {
		t.Errorf("new page changed:\n%s", got)
	}
}
