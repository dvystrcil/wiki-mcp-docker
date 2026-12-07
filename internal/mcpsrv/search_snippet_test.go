package mcpsrv

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// fictionWithFinalWar is the shape from wiki-mcp-docker#52: the phrase the
// author searches for is a section heading deep inside a page whose name
// says nothing about it.
func fictionWithFinalWar(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/syntheses/timeline-bounty-incident-turf-war.md", `---
type: synthesis
domain: fiction
tags: [synthesis, timeline]
---
# Timeline: Bounty Incident & Inner-City Turf War

## Chronological Sequence

### ~Year +10 — Jen & Son Murder; Bounty Incident

The war years start here, long before the arc ends.

### ~Year +15 — Inner-City Turf War; Final War Arc

> **Author correction:** the turf war is ongoing across the middle books and eases around Book 6.

## Communications Blackout

Nothing about the final battle here.
`)
	writeWikiFile(t, root, "fiction/entities/minna.md", `---
type: entity
domain: fiction
aliases: ["Min"]
---
# Minna Millson

She hears about a war while at the cabin, and her final decision comes later in a long arc.
`)
	writeWikiFile(t, root, "fiction/entities/tom.md", `---
type: entity
domain: fiction
aliases: ["Tien", "Final War Arc hero"]
---
# Tom

A pilot.
`)
	return root
}

func hitBySlug(t *testing.T, out map[string]any, slug string) map[string]any {
	t.Helper()
	results, _ := out["results"].([]any)
	for _, r := range results {
		m, _ := r.(map[string]any)
		if m["slug"] == slug {
			return m
		}
	}
	t.Fatalf("no hit %q in %v", slug, hitSlugs(out))
	return nil
}

// AC1 + AC2 of #52: a heading match names the section and the snippet
// carries the heading, so a model can see why the hit matched.
func TestWikiSearch_SnippetNamesMatchedSection(t *testing.T) {
	sess := sessionFor(t, fictionWithFinalWar(t))
	out := callSearch(t, sess, "fiction", "Final War Arc")
	h := hitBySlug(t, out, "timeline-bounty-incident-turf-war")
	const heading = "~Year +15 — Inner-City Turf War; Final War Arc"
	if got := h["section"]; got != heading {
		t.Errorf("section = %q, want %q", got, heading)
	}
	snip, _ := h["snippet"].(string)
	if !strings.Contains(snip, heading) {
		t.Errorf("snippet does not carry the matched heading: %q", snip)
	}
	if !strings.Contains(snip, "Author correction") {
		t.Errorf("snippet does not start the section's text: %q", snip)
	}
}

// A body match names the heading it sits under and shows the text around it.
func TestWikiSearch_SnippetForBodyMatch(t *testing.T) {
	sess := sessionFor(t, fictionWithFinalWar(t))
	out := callSearch(t, sess, "fiction", "cabin")
	h := hitBySlug(t, out, "minna")
	if got := h["section"]; got != "Minna Millson" {
		t.Errorf("section = %q, want the heading above the match", got)
	}
	if snip, _ := h["snippet"].(string); !strings.Contains(snip, "at the cabin") {
		t.Errorf("snippet lacks the matched text: %q", snip)
	}
}

// A long body is cut near the match, not from the top, and stays small.
func TestWikiSearch_SnippetIsBoundedAndCentred(t *testing.T) {
	root := t.TempDir()
	long := strings.Repeat("filler words go here. ", 60) + "The beacon is lit. " + strings.Repeat("more filler text. ", 60)
	writeWikiFile(t, root, "fiction/entities/beacon.md", "# Beacon\n\n"+long+"\n")
	sess := sessionFor(t, root)
	h := hitBySlug(t, callSearch(t, sess, "fiction", "lit"), "beacon")
	snip, _ := h["snippet"].(string)
	if !strings.Contains(snip, "beacon is lit") {
		t.Errorf("snippet is not around the match: %q", snip)
	}
	if n := utf8.RuneCountInString(snip); n > snippetMaxRunes+2 {
		t.Errorf("snippet is %d runes, cap is %d", n, snippetMaxRunes)
	}
	if strings.Contains(snip, "\n") {
		t.Errorf("snippet keeps newlines: %q", snip)
	}
}

// AC3: the existing fields are unchanged, and a hit that matched only on
// metadata (alias here) gets no invented snippet.
func TestWikiSearch_SnippetKeepsContractAndSkipsMetadataOnly(t *testing.T) {
	sess := sessionFor(t, fictionWithFinalWar(t))
	out := callSearch(t, sess, "fiction", "Tien")
	h := hitBySlug(t, out, "tom")
	for _, k := range []string{"domain", "type", "slug", "aliases", "tags"} {
		if _, ok := h[k]; !ok {
			t.Errorf("hit lost field %q: %v", k, h)
		}
	}
	if _, ok := h["snippet"]; ok {
		t.Errorf("metadata-only match got a snippet: %v", h["snippet"])
	}
	if _, ok := h["body"]; ok {
		t.Errorf("search hit carries the full body")
	}
}

// A section named for the query beats a body line holding the same words:
// the heading says what the whole section is about.
func TestWikiSearch_SnippetHeadingWinsTie(t *testing.T) {
	root := t.TempDir()
	writeWikiFile(t, root, "fiction/syntheses/arcs.md", "# Arcs\n\nThe Final War Arc is mentioned in passing here.\n\n## Final War Arc\n\nThe real section.\n")
	sess := sessionFor(t, root)
	h := hitBySlug(t, callSearch(t, sess, "fiction", "Final War Arc"), "arcs")
	if got := h["section"]; got != "Final War Arc" {
		t.Errorf("section = %q, want the heading named for the query", got)
	}
}
