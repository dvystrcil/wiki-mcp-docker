// Package mcpsrv wires the wiki-mcp tools into an MCP server.
package mcpsrv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dvystrcil/wiki-mcp-docker/internal/wiki"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RegisterAll attaches every wiki-mcp tool to the given server.
func RegisterAll(server *mcp.Server, store *wiki.Store) []string {
	names := []string{}
	for _, t := range []struct {
		name string
		add  func(*mcp.Server, *wiki.Store)
	}{
		{"wiki_lookup", addLookup},
		{"wiki_search", addSearch},
		{"wiki_neighbors", addNeighbors},
		{"wiki_write", addWrite},
		{"wiki_edit_section", addEditSection},
		{"wiki_list_domains", addListDomains},
		{"wiki_import", addImport},
		{"wiki_audit", addAudit},
	} {
		t.add(server, store)
		names = append(names, t.name)
	}
	return names
}

// ---- helpers ----

// readOnly marks a tool that only reads the wiki. Clients that ask before a
// tool that might write (TinyWebUI's toolApproval 'writes') treat a tool with
// no annotation as a write, so without it every wiki_search asked the author.
// wiki_write and wiki_import change things and carry none.
func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}

func jsonResult(v any) *mcp.CallToolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errorResult(fmt.Sprintf("marshal result: %v", err))
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
	}
}

func textResult(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: s}},
	}
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func decodeArgs(req *mcp.CallToolRequest, dst any) *mcp.CallToolResult {
	if len(req.Params.Arguments) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params.Arguments, dst); err != nil {
		return errorResult(fmt.Sprintf("decode arguments: %v", err))
	}
	return nil
}

// pageSummary renders a Page in JSON-friendly form for responses.
func pageSummary(p wiki.Page, includeBody bool) map[string]any {
	out := map[string]any{
		"domain":  p.Domain,
		"type":    p.Type,
		"slug":    p.Slug,
		"aliases": p.Aliases,
		"tags":    p.Tags,
	}
	if includeBody {
		out["body"] = p.Body
		out["frontmatter"] = p.Frontmatter
	}
	return out
}

// ---- tool: wiki_lookup ----

func addLookup(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name:        "wiki_lookup",
		Annotations: readOnly(),
		Description: "Fetch a single wiki page by its (domain, slug). Returns the page's frontmatter, body, metadata, " +
			"`sections` (its headings, each with its level, e.g. \"## Identity\") and `total_chars`. Use this when you know the exact page you need. For finding pages " +
			"by content/keywords, use wiki_search instead. Pages can be long: pass `section` to get one section, or " +
			"`max_chars` to cap the body (then `offset` = `next_offset` for the rest). " +
			"Before rewriting an existing page with wiki_write, read it in full (no section, no max_chars).",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain":    {Type: "string", Description: "Wiki domain, e.g. \"one-ring\" or \"homelab\"."},
				"slug":      {Type: "string", Description: "Page slug (filename without .md), e.g. \"del\" or \"mcp-client\"."},
				"section":   {Type: "string", Description: "Optional. Return only this section (a heading from `sections`, case-insensitive), up to the next heading of the same or higher level."},
				"max_chars": {Type: "integer", Description: "Optional. Cap the returned body at this many characters. If `truncated` is true, call again with `offset` = `next_offset`."},
				"offset":    {Type: "integer", Description: "Optional. Where to start in the body (or section), from a previous `next_offset`. Default 0."},
			},
			Required: []string{"domain", "slug"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain   string `json:"domain"`
			Slug     string `json:"slug"`
			Section  string `json:"section"`
			MaxChars int    `json:"max_chars"`
			Offset   int    `json:"offset"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		if args.MaxChars < 0 || args.Offset < 0 {
			return errorResult("max_chars and offset must be >= 0"), nil
		}
		p, err := store.Lookup(args.Domain, args.Slug)
		if err != nil {
			if errors.Is(err, wiki.ErrPageNotFound) {
				return errorResult(notFoundMessage(args.Domain, args.Slug, err)), nil
			}
			return errorResult(err.Error()), nil
		}
		out := pageSummary(p, true)
		hs := headings(p.Body)
		out["sections"] = sectionNames(hs)
		text := p.Body
		if args.Section != "" {
			sec, matched, ok := sectionBody(p.Body, hs, args.Section)
			if !ok {
				return errorResult(unknownSection(args.Section, hs)), nil
			}
			text = sec
			out["section"] = matched
		}
		page, next := window(text, args.Offset, args.MaxChars)
		out["body"] = page
		out["total_chars"] = len(text)
		out["truncated"] = next >= 0
		if next >= 0 {
			out["next_offset"] = next
		}
		return jsonResult(out), nil
	})
}

// importableDomains are the wiki domains wiki_import can actually fill.
// wiki_import sources from Tolkien Gateway, so naming it as a recovery path
// for any other domain would point the model at a tool that cannot serve it.
var importableDomains = map[string]bool{"one-ring": true}

// notFoundMessage renders wiki_lookup's not-found error and, where an import
// path exists, names wiki_import inline. Stating the escape hatch in
// wiki_import's own description was not enough to get the model to reach for
// it (homelab#312: zero calls across 40 prompts), so the recovery path has to
// travel in the response the model is already reading.
func notFoundMessage(domain, slug string, err error) string {
	if !importableDomains[domain] {
		return err.Error()
	}
	return fmt.Sprintf(
		"%v.\n\n"+
			"If %q is a real, canonical Tolkien term, your next action should be "+
			"wiki_import(domain=%q, term=%q). That fetches it from Tolkien Gateway and "+
			"stores it, so this lookup succeeds now and in every later conversation.\n\n"+
			"Do NOT answer from training data without calling wiki_import first. "+
			"If wiki_import returns not_found, the term is non-canonical or misspelled — "+
			"say so plainly rather than inventing detail.",
		err, slug, domain, slug)
}

// ---- tool: wiki_search ----

// A broad query can match most of a domain; every result costs the model
// context, so wiki_search returns the best few unless asked (#43).
const (
	searchDefaultLimit = 10
	searchMaxLimit     = 50
)

func addSearch(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name:        "wiki_search",
		Annotations: readOnly(),
		Description: "Search a domain's wiki pages by keyword. Each query word is matched on its own against aliases, slug, title, tags, and body — case-insensitive. " +
			"Returns pages matching at least half of the words, best first (more words matched, and alias/slug/title hits, rank higher). " +
			"`hits` is the total; at most `limit` results (default 10) are returned, and `truncated` is true when more matched. Returns the metadata of each hit and, when the body matched, " +
			"`section` (the heading the match sits under) and `snippet` (up to 200 characters of the matching text): a page can match on a " +
			"section deep inside it that its name does not mention. Call wiki_lookup (with `section`) to read the page.",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain": {Type: "string", Description: "Wiki domain to search within."},
				"query":  {Type: "string", Description: "Keywords to match; words are matched independently, so extra words do not hide a page."},
				"limit":  {Type: "integer", Description: "Optional. Most results to return, best first. Default 10, maximum 50."},
			},
			Required: []string{"domain", "query"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain string `json:"domain"`
			Query  string `json:"query"`
			Limit  int    `json:"limit"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		pages, err := store.Search(args.Domain, args.Query)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		limit := args.Limit
		if limit <= 0 {
			limit = searchDefaultLimit
		}
		limit = min(limit, searchMaxLimit)
		shown := pages[:min(limit, len(pages))]
		results := make([]map[string]any, len(shown))
		for i, p := range shown {
			results[i] = pageSummary(p, false)
			if section, snippet, ok := searchMatch(p.Body, args.Query); ok {
				results[i]["section"] = section
				results[i]["snippet"] = snippet
			}
		}
		out := map[string]any{
			"domain":  args.Domain,
			"query":   args.Query,
			"hits":    len(pages),
			"results": results,
		}
		if len(shown) < len(pages) {
			out["truncated"] = true
		}
		if len(results) == 0 && importableDomains[args.Domain] {
			out["hint"] = zeroHitHint(args.Domain, args.Query)
		}
		return jsonResult(out), nil
	})
}

// zeroHitHint names wiki_import on an empty search result. A zero-hit search
// is where the model actually gets stuck — 8 of 9 dead ends across the AC4a
// eval runs, against 1 for wiki_lookup's not-found. Saying so in the tool
// description and the system prompt did not move it; this puts the recovery
// path in the result the model is reading.
//
// The query is often a phrase ("Grey Havens Mithlond to Rivendell road"),
// not a page name, so the hint asks for the place name rather than echoing
// the query into term=.
func zeroHitHint(domain, query string) string {
	return fmt.Sprintf(
		"No wiki page matched %q. If that query names a real, canonical Tolkien "+
			"place, call wiki_import(domain=%q, term=\"<the place name>\") now — "+
			"pass the place itself (e.g. \"Fornost\"), not the whole query — then "+
			"wiki_lookup the slug it returns.\n\n"+
			"Do NOT answer from training data without trying wiki_import first. "+
			"If wiki_import returns not_found, the place is non-canonical or "+
			"misspelled — say so plainly rather than inventing detail.",
		query, domain)
}

// ---- tool: wiki_neighbors ----

func addNeighbors(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name:        "wiki_neighbors",
		Annotations: readOnly(),
		Description: "Return all pages directly linked from the given page via [[wikilink]] syntax. Handles in-domain, " +
			"cross-section, and cross-domain links. Only RESOLVED links appear (broken wikilinks are silently skipped).",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain": {Type: "string"},
				"slug":   {Type: "string"},
			},
			Required: []string{"domain", "slug"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain string `json:"domain"`
			Slug   string `json:"slug"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		neighbors, err := store.Neighbors(args.Domain, args.Slug)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		results := make([]map[string]any, len(neighbors))
		for i, p := range neighbors {
			results[i] = pageSummary(p, false)
		}
		return jsonResult(map[string]any{
			"from":      map[string]string{"domain": args.Domain, "slug": args.Slug},
			"neighbors": results,
		}), nil
	})
}

// ---- tool: wiki_write ----

func addWrite(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name: "wiki_write",
		Description: "Create or overwrite a wiki page. Writes to the local mount; a git-sync sidecar in the deploy pod " +
			"commits + pushes on a separate schedule. WILL REFUSE: writes under raw/ (immutable per AGENTS.md), invalid " +
			"domain/slug (must be lowercase-kebab), or an invalid type (a folder: entities/concepts/sources/syntheses, or the page's type: entity/concept/source/synthesis). " +
			"Provide the FULL page body including the YAML frontmatter. " +
			"The response includes a `dangling` list — any [[wikilink]] in the body you just wrote that doesn't " +
			"resolve to an existing page in any domain. Each entry is either a target you should write next " +
			"(offer the author a stub) or a slug typo / speculative reference that should be pruned (offer " +
			"the author the prune). Resolve before moving on so the link graph stays clean. " +
			"It also includes `schema_violations` -- every way the page breaks the domain's page schema " +
			"(missing frontmatter `type`, missing required frontmatter keys, missing required `## ` sections, " +
			"type/domain not matching the path). The page IS written either way, except that a body with no frontmatter `type` " +
			"is refused and nothing is written, as is a missing or empty `body`, and a rewrite that leaves out a section the page has " +
			"now (name it in `remove_sections` only when the author asked to delete it); if the list is non-empty, " +
			"rewrite the page to fix every entry before moving on. `schema_checked: false` means no schema " +
			"was available, not that the page is clean. " +
			"`escaped_table_links` counts [[slug|Display]] links inside markdown table rows that were saved as " +
			"[[slug\\|Display]] (an unescaped pipe splits the table cell); the saved body differs from yours by exactly that. " +
			"When it overwrites a page, the existing frontmatter keeps its key order and spelling: only values you changed change, " +
			"keys you left out are removed, new keys are appended, and a null/empty key the page lacks is not added " +
			"(`frontmatter_layout_kept: true`). To change part of a page, wiki_edit_section is cheaper. " +
			"For a fiction page, `bible_link` is the page's `bible:` value or \"missing\"; when missing, `bible_link_hint` says what to ask the author.",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain": {Type: "string", Description: "Target domain, e.g. \"one-ring\"."},
				"type":   {Type: "string", Description: "Page type: the folder (entities, concepts, sources, syntheses) or the page's own type (entity, concept, source, synthesis).", Enum: []any{"entities", "concepts", "sources", "syntheses", "entity", "concept", "source", "synthesis"}},
				"slug":   {Type: "string", Description: "Slug (filename without .md). Must be lowercase-kebab."},
				"body":   {Type: "string", Description: "Full page content including YAML frontmatter at the top."},
				"remove_sections": {Type: "array", Items: &jsonschema.Schema{Type: "string"},
					Description: "Optional. Headings of existing sections this rewrite deletes or renames, subsections included. Only when the author asked for that."},
			},
			Required: []string{"domain", "type", "slug", "body"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain string   `json:"domain"`
			Type   string   `json:"type"`
			Slug   string   `json:"slug"`
			Body   string   `json:"body"`
			Remove []string `json:"remove_sections"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		// A body sent under the wrong argument name decodes as "" and used
		// to overwrite the page with an empty file (#63).
		if strings.TrimSpace(args.Body) == "" {
			return errorResult("missing or empty body: send the full page, frontmatter included, as `body`; nothing was written"), nil
		}
		// A table row's [[slug|Display]] renders as two broken cells on
		// Quartz; save the escaped form and report how many were changed.
		// The page's own type (synthesis) names the same folder (#54).
		if dir, ok := wiki.TypeDir(args.Type); ok {
			args.Type = dir
		}
		body, escaped := wiki.EscapeTableWikilinks(args.Body)
		// Rewriting an existing page keeps its frontmatter's order and
		// spelling; only changed values change (llm-wiki 590f42d).
		kept := false
		var lost []string // sections of the old page the new body leaves out
		if page, err := store.Lookup(args.Domain, args.Slug); err == nil && page.TypeDir == args.Type {
			lost = lostSections(args.Domain, page.Body, body, args.Remove)
			if raw, err := os.ReadFile(page.Path); err == nil {
				body, kept = keepFrontmatterLayout(string(raw), body)
			}
		}
		args.Body = body
		// Lenient schema check (wiki-mcp-docker#1): the write lands and the
		// violations ride back with it, like `dangling`, so the model fixes
		// them next turn instead of a human weeks later. The one exception
		// is a page with no frontmatter `type` at all: that is never a page,
		// and the #63 incident wrote one over a real page.
		violations, checked := store.ValidatePage(args.Domain, args.Type, args.Body)
		for _, v := range violations {
			if v.Rule == "missing_frontmatter" {
				return errorResult("missing_frontmatter: " + v.Detail + " Send the full page with its YAML frontmatter (including `type`) at the top; nothing was written"), nil
			}
		}
		if len(lost) > 0 {
			return errorResult(lostSectionsMessage(args.Slug, lost)), nil
		}
		if err := store.Write(args.Domain, args.Type, args.Slug, args.Body); err != nil {
			return errorResult(err.Error()), nil
		}
		// Surface dangling [[wikilinks]] in the just-written body so the
		// model sees the deltas inside its own action's response — no
		// separate audit call needed.
		dangling, _ := store.DanglingInBody(args.Domain, args.Body)
		out := map[string]any{
			"path":                    fmt.Sprintf("wiki/%s/%s/%s.md", args.Domain, args.Type, args.Slug),
			"bytes":                   len(args.Body),
			"dangling":                dangling,
			"schema_checked":          checked,
			"schema_violations":       violations,
			"escaped_table_links":     escaped,
			"frontmatter_layout_kept": kept,
		}
		addBibleLink(out, args.Domain, args.Body)
		return jsonResult(out), nil
	})
}

// ---- tool: wiki_list_domains ----

func addListDomains(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name:        "wiki_list_domains",
		Annotations: readOnly(),
		Description: "List all domains in the wiki (one-ring, homelab, fiction, etc.). Useful when the caller doesn't know which domain a topic lives in.",
		InputSchema: &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{}},
	}
	server.AddTool(tool, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		domains, err := store.ListDomains()
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return jsonResult(map[string]any{"domains": domains}), nil
	})
}

// ---- tool: wiki_audit ----

func addAudit(server *mcp.Server, store *wiki.Store) {
	tool := &mcp.Tool{
		Name:        "wiki_audit",
		Annotations: readOnly(),
		Description: "Audit the link-graph health of a domain. Returns hubs (most-linked-to pages), " +
			"orphans (pages no one links to), and dangling wikilink targets that don't resolve to any " +
			"existing page in any domain. Reports state; does NOT mutate. Call this at the end of a " +
			"writing session — orphans are entities to weave in, dangling targets are entities to write " +
			"next (or links to remove if the target was speculative).",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"domain": {Type: "string", Description: "Domain to audit (e.g., fiction, one-ring, homelab)."},
			},
			Required: []string{"domain"},
		},
	}
	server.AddTool(tool, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Domain string `json:"domain"`
		}
		if e := decodeArgs(req, &args); e != nil {
			return e, nil
		}
		report, err := store.Audit(args.Domain)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return jsonResult(report), nil
	})
}
