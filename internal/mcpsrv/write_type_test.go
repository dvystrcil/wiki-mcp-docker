package mcpsrv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callWriteArgs(t *testing.T, sess *mcp.ClientSession, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	b, _ := json.Marshal(args)
	res, err := sess.CallTool(t.Context(), &mcp.CallToolParams{Name: "wiki_write", Arguments: json.RawMessage(b)})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	return res
}

// #54: twui chat a458d9f5 sent type="synthesis" (the page's own frontmatter
// word), was refused, then wrote `type: syntheses` into the frontmatter.
// The singular and the folder name map one to one, so both are accepted.
func TestWikiWrite_AcceptsSingularType(t *testing.T) {
	for singular, dir := range map[string]string{"entity": "entities", "concept": "concepts", "source": "sources", "synthesis": "syntheses"} {
		root := t.TempDir()
		sess := sessionFor(t, root)
		res := callWriteArgs(t, sess, map[string]any{"domain": "fiction", "type": singular, "slug": "page-x",
			"body": "---\ntype: " + singular + "\ndomain: fiction\n---\n# X\n"})
		if res.IsError {
			t.Errorf("type %q refused: %s", singular, resultText(res))
			continue
		}
		var out map[string]any
		_ = json.Unmarshal([]byte(resultText(res)), &out)
		if want := "wiki/fiction/" + dir + "/page-x.md"; out["path"] != want {
			t.Errorf("type %q: path = %v, want %s", singular, out["path"], want)
		}
		if _, err := os.Stat(filepath.Join(root, "fiction", dir, "page-x.md")); err != nil {
			t.Errorf("type %q: not written to %s/: %v", singular, dir, err)
		}
		if _, err := os.Stat(filepath.Join(root, "fiction", singular)); err == nil {
			t.Errorf("type %q: created a %s/ folder", singular, singular)
		}
	}
}

func TestWikiWrite_RejectsUnknownType(t *testing.T) {
	root := t.TempDir()
	sess := sessionFor(t, root)
	res := callWriteArgs(t, sess, map[string]any{"domain": "fiction", "type": "chapter", "slug": "page-x", "body": "# X\n"})
	if !res.IsError {
		t.Fatalf("type chapter accepted: %s", resultText(res))
	}
	msg := resultText(res)
	for _, want := range []string{"syntheses", "synthesis"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error does not name %q: %s", want, msg)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("refused write left files: %v", entries)
	}
}
