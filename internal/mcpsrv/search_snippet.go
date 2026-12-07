package mcpsrv

import (
	"strings"
	"unicode/utf8"

	"github.com/dvystrcil/wiki-mcp-docker/internal/wiki"
)

// snippetMaxRunes caps a search hit's snippet. Every result costs the model
// context (#43), so this is enough to show why a page matched, not to read it.
const snippetMaxRunes = 200

// searchMatch says where in body a search query matched, so a model can
// judge a hit by more than its slug (wiki-mcp-docker#52: "Final War Arc" was
// a section heading inside timeline-bounty-incident-turf-war, the top hit,
// and the model never opened it). It scores every heading and every body
// line by how many query words it holds, with a bonus for the whole phrase,
// and picks the best; a heading wins a tie, because a section named for the
// query is the strongest reason a page matched.
//
// section is the heading the match sits under ("" above the first heading).
// ok is false when the query matched only the page's metadata (alias, slug,
// tag) and nothing in the body: there is no text to show.
func searchMatch(body, query string) (section, snippet string, ok bool) {
	phrase := strings.ToLower(strings.TrimSpace(query))
	terms := wiki.QueryTerms(query)
	if len(terms) == 0 {
		return "", "", false
	}
	score := func(lower string) int {
		n := 0
		for _, t := range terms {
			if strings.Contains(lower, t) {
				n++
			}
		}
		if n > 0 && len(terms) > 1 && strings.Contains(lower, phrase) {
			n += len(terms)
		}
		return n
	}

	hs := headings(body)
	isHeading := map[int]bool{}
	bestH, bestHScore := -1, 0
	for i, h := range hs {
		isHeading[h.start] = true
		if s := score(strings.ToLower(h.text)); s > bestHScore {
			bestH, bestHScore = i, s
		}
	}
	bestLine, bestLScore, bestOff := "", 0, 0
	off := 0
	for _, line := range strings.SplitAfter(body, "\n") {
		if !isHeading[off] {
			if s := score(strings.ToLower(line)); s > bestLScore {
				bestLine, bestLScore, bestOff = line, s, off
			}
		}
		off += len(line)
	}

	if bestH >= 0 && bestHScore >= bestLScore {
		h := hs[bestH]
		text, _, _ := sectionBody(body, hs, h.text)
		if i := strings.Index(text, "\n"); i >= 0 {
			text = text[i+1:]
		} else {
			text = ""
		}
		return h.text, clip(flatten(h.text+": "+text), 0), true
	}
	if bestLScore == 0 {
		return "", "", false
	}
	for _, h := range hs {
		if h.start > bestOff {
			break
		}
		section = h.text
	}
	return section, clip(flatten(bestLine), matchRune(bestLine, phrase, terms)), true
}

// matchRune is the rune index in line of the phrase, else of the earliest
// query word. Lowercasing can change a string's byte length outside ASCII;
// then offsets do not carry over and the line is shown from its start.
func matchRune(line, phrase string, terms []string) int {
	lower := strings.ToLower(line)
	if len(lower) != len(line) {
		return 0
	}
	at := strings.Index(lower, phrase)
	if at < 0 {
		for _, t := range terms {
			if i := strings.Index(lower, t); i >= 0 && (at < 0 || i < at) {
				at = i
			}
		}
	}
	if at < 0 {
		return 0
	}
	return utf8.RuneCountInString(flatten(line[:at]))
}

// flatten collapses runs of whitespace, newlines included, to one space.
func flatten(s string) string { return strings.Join(strings.Fields(s), " ") }

// clip cuts s to snippetMaxRunes runes, starting a third of the window
// before the rune at, and marks a cut end with "…".
func clip(s string, at int) string {
	r := []rune(s)
	if len(r) <= snippetMaxRunes {
		return s
	}
	start := max(0, min(at-snippetMaxRunes/3, len(r)-snippetMaxRunes))
	end := start + snippetMaxRunes
	out := string(r[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}
