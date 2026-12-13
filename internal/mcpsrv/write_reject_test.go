package mcpsrv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #63: a wiki_write that sent the page under the wrong argument name
// (`content`, not `body`) returned `bytes: 0` and still wrote: the page
// became an empty file and git-sync committed it. A missing, empty or
// whitespace-only body is refused and nothing is written.
func TestWikiWrite_RefusesMissingOrEmptyBody(t *testing.T) {
	cases := map[string]map[string]any{
		"missing body":     {"domain": "fiction", "type": "entities", "slug": "alpha", "content": "---\ntype: entity\n---\n"},
		"empty body":       {"domain": "fiction", "type": "entities", "slug": "alpha", "body": ""},
		"whitespace body":  {"domain": "fiction", "type": "entities", "slug": "alpha", "body": "   "},
		"newlines and tab": {"domain": "fiction", "type": "entities", "slug": "alpha", "body": "\n\t\n"},
		"new page, empty":  {"domain": "fiction", "type": "entities", "slug": "brand-new", "body": ""},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			root := wikiFixture(t)
			alpha := filepath.Join(root, "fiction", "entities", "alpha.md")
			before, err := os.ReadFile(alpha)
			if err != nil {
				t.Fatal(err)
			}
			res := callWriteArgs(t, sessionFor(t, root), args)
			if !res.IsError {
				t.Fatalf("want an error result, got %s", resultText(res))
			}
			if !strings.Contains(resultText(res), "missing or empty body") {
				t.Errorf("error should say \"missing or empty body\", got %q", resultText(res))
			}
			after, err := os.ReadFile(alpha)
			if err != nil || string(after) != string(before) {
				t.Errorf("existing page changed: err=%v\n%s", err, after)
			}
			if _, err := os.Stat(filepath.Join(root, "fiction", "entities", "brand-new.md")); !os.IsNotExist(err) {
				t.Errorf("a refused write created a file: %v", err)
			}
		})
	}
}

// #63 AC3: the same incident came back with `missing_frontmatter` (high) in
// `schema_violations` and the file written anyway. A page with no frontmatter
// `type` is never a valid page, so that one violation refuses the write.
// Other violations stay lenient (#1): see
// TestWikiWrite_ReportsSchemaViolationsButStillWrites.
func TestWikiWrite_RefusesMissingFrontmatter(t *testing.T) {
	store, root := storeWithSchema(t)
	sess := sessionForStore(t, store)
	for name, slug := range map[string]string{"new page": "zeta", "existing page": "alpha"} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(root, "fiction", "entities", slug+".md")
			before, beforeErr := os.ReadFile(p)
			res := callWriteArgs(t, sess, map[string]any{"domain": "fiction", "type": "entities", "slug": slug,
				"body": "# Zeta\n\nprose with no frontmatter\n"})
			if !res.IsError {
				t.Fatalf("want an error result, got %s", resultText(res))
			}
			if !strings.Contains(resultText(res), "missing_frontmatter") {
				t.Errorf("error should name missing_frontmatter, got %q", resultText(res))
			}
			after, afterErr := os.ReadFile(p)
			if (beforeErr == nil) != (afterErr == nil) || string(after) != string(before) {
				t.Errorf("a refused write changed %s: before err=%v, after err=%v\n%s", slug, beforeErr, afterErr, after)
			}
		})
	}
}
