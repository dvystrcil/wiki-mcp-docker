package mcpsrv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dvystrcil/wiki-mcp-docker/internal/wiki"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---- tool: wiki_edit_section ----
//
// wiki_write replaces a whole page, so a one-line change resends all of it
// and risks every other line. In twui chat a458d9f5 a heading rename came
// back with the frontmatter reordered, `aliases: null` added and
// author_validated quoted (#55). This tool replaces one section and leaves
// every other byte of the file as it was.

func addEditSection(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name: "wiki_edit_section",
		Description: "Replace ONE section of an existing wiki page, leaving the rest of the file byte-for-byte unchanged " +
			"(frontmatter included). Prefer this to wiki_write for any change to an existing page that fits in one section, " +
			"including renaming a heading. A section runs from its heading line to the next heading of the same or a higher " +
			"level, so its subsections are part of it: name the DEEPEST heading that holds the change (to change a line under " +
			"\"### Physical\", pass \"Physical\", not the \"## Identity\" above it). `section` names the heading as wiki_lookup lists it in `sections`. " +
			"`text` is the whole new section and must START with a heading of the same level (`sections` shows it); " +
			"to RENAME a heading, send only the new heading line as `text` (e.g. \"# New Title\") and everything under it is kept, " +
			"which works for the page title too. Otherwise `text` " +
			"may hold deeper subheadings but no heading of the same or a higher level. Refuses, writing nothing, if the page " +
			"or section does not exist, if two headings share that name, if `text` breaks those rules, or if `text` leaves out a " +
			"subsection the section has now (name it in `remove_subsections` only when the author asked to delete it). " +
			"Read the whole section first (wiki_lookup with `section` and no `max_chars`). The response reports `dangling` links in the new text and the page's " +
			"`schema_violations`, and for a fiction page `bible_link` and `bible_link_hint`, as wiki_write does.",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain":  {Type: "string", Description: "Wiki domain, e.g. \"fiction\"."},
				"slug":    {Type: "string", Description: "Slug of the existing page."},
				"section": {Type: "string", Description: "The heading to replace, as listed in wiki_lookup's `sections` (case-insensitive)."},
				"text":    {Type: "string", Description: "The new section, starting with its heading line at the same level. Only a heading line renames the heading and keeps the section's content."},
				"remove_subsections": {Type: "array", Items: &jsonschema.Schema{Type: "string"},
					Description: "Optional. Headings of subsections this edit deletes, nested ones included. Only when the author asked to delete them."},
			},
			Required: []string{"domain", "slug", "section", "text"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain  string   `json:"domain"`
			Slug    string   `json:"slug"`
			Section string   `json:"section"`
			Text    string   `json:"text"`
			Remove  []string `json:"remove_subsections"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		page, err := store.Lookup(args.Domain, args.Slug)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		raw, err := os.ReadFile(page.Path)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		text, escaped := wiki.EscapeTableWikilinks(args.Text)
		updated, heading, err := replaceSection(string(raw), page.Body, args.Section, text, args.Remove)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		if err := store.Write(args.Domain, page.TypeDir, args.Slug, updated); err != nil {
			return errorResult(err.Error()), nil
		}
		dangling, _ := store.DanglingInBody(args.Domain, text)
		violations, checked := store.ValidatePage(args.Domain, page.TypeDir, updated)
		out := map[string]any{
			"path":                fmt.Sprintf("wiki/%s/%s/%s.md", args.Domain, page.TypeDir, args.Slug),
			"section":             heading,
			"bytes":               len(updated),
			"dangling":            dangling,
			"schema_checked":      checked,
			"schema_violations":   violations,
			"escaped_table_links": escaped,
		}
		addBibleLink(out, args.Domain, updated)
		return jsonResult(out), nil
	})
}

// replaceSection returns raw with the section named name, in body (raw's
// text after the frontmatter, a suffix of raw), replaced by text. It returns
// the new section's heading text. The line breaks that ended the old section
// end the new one, so the spacing before the next heading stays as it was.
func replaceSection(raw, body, name, text string, remove []string) (string, string, error) {
	want := headingKey(name)
	if want == "" {
		return "", "", errors.New("section is empty: name a heading from wiki_lookup's `sections`")
	}
	hs := headings(body)
	idx := -1
	for i, h := range hs {
		if strings.ToLower(h.text) != want {
			continue
		}
		if idx >= 0 {
			return "", "", fmt.Errorf("two headings are named %q; this page needs wiki_write (read it in full first)", hs[i].text)
		}
		idx = i
	}
	if idx < 0 {
		return "", "", errors.New(unknownSection(name, hs))
	}
	h := hs[idx]
	end := len(body)
	for _, n := range hs[idx+1:] {
		if n.level <= h.level {
			end = n.start
			break
		}
	}

	text = strings.TrimLeft(text, "\n")
	th := headings(text)
	if len(th) == 0 || th[0].start != 0 {
		return "", "", fmt.Errorf("text must start with the section's heading line (%s %s)", strings.Repeat("#", h.level), h.text)
	}
	if th[0].level != h.level {
		return "", "", fmt.Errorf("text starts with a level-%d heading; %q is level %d", th[0].level, h.text, h.level)
	}
	for _, n := range th[1:] {
		if n.level <= h.level {
			return "", "", fmt.Errorf("text holds another heading at level %d or higher (%q): edit one section at a time", h.level, n.text)
		}
	}

	// Only a heading line: rename the heading and keep everything under it.
	// Without this, renaming a page title (the H1 section is the whole page)
	// meant resending the whole page (#55 live check).
	if len(th) == 1 && strings.TrimSpace(text[lineEnd(text, 0):]) == "" {
		le := lineEnd(body, h.start)
		line := strings.TrimRight(text[:lineEnd(text, 0)], "\n")
		nl := body[h.start:le][len(strings.TrimRight(body[h.start:le], "\n")):]
		prefix := raw[:len(raw)-len(body)]
		return prefix + body[:h.start] + line + nl + body[le:], th[0].text, nil
	}

	old := body[h.start:end]
	if lost := lostSubsections(headings(old), th, remove); len(lost) > 0 {
		return "", "", lostSubsectionsError(h.text, lost)
	}
	trail := old[len(strings.TrimRight(old, "\n")):]
	newSection := strings.TrimRight(text, "\n") + trail
	prefix := raw[:len(raw)-len(body)]
	return prefix + body[:h.start] + newSection + body[end:], th[0].text, nil
}

// lineEnd returns the offset just past the line that starts at start,
// including its newline, or len(s) for the last line.
func lineEnd(s string, start int) int {
	if i := strings.IndexByte(s[start:], '\n'); i >= 0 {
		return start + i + 1
	}
	return len(s)
}
