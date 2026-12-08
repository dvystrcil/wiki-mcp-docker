package mcpsrv

import "strings"

// bibleLinkDomain is the one domain with a story bible behind it.
const bibleLinkDomain = "fiction"

// bibleLinkHint rides back on every fiction write or edit whose page has no
// `bible:` key (homelab#2855). bible-reconcile (llm-wiki#55) reads only
// linked pages, and a prompt rule alone was ignored in twui chat adc7aa1a:
// the reminder has to be in the result the model is reading.
const bibleLinkHint = "This fiction page has no `bible:` frontmatter key, so the daily bible-reconcile job " +
	"never offers its facts to the story bible. If the page is about something with its own `## ` section in a " +
	"bible/ file (usually bible/characters.md or bible/locations.md), ask the author whether to link it: " +
	"bible: \"<file>#<exact heading>\", with the heading copied from a story_read in this chat. " +
	"If they say yes, read the page in full and wiki_write it with only that line added to the frontmatter " +
	"(wiki_edit_section cannot change frontmatter). If you have not read the exact heading, never guess it."

// addBibleLink sets bible_link ("missing" or the page's value) and, when
// missing, bible_link_hint on a fiction write/edit result. Other domains
// get nothing.
func addBibleLink(out map[string]any, domain, page string) {
	if domain != bibleLinkDomain {
		return
	}
	if ref := bibleRef(page); ref != "" {
		out["bible_link"] = ref
		return
	}
	out["bible_link"] = "missing"
	out["bible_link_hint"] = bibleLinkHint
}

// bibleRef returns the unquoted `bible:` value from page's frontmatter, or "".
func bibleRef(page string) string {
	lines, _, ok := splitFrontmatter(page)
	if !ok {
		return ""
	}
	for _, l := range lines {
		if v, found := strings.CutPrefix(l, "bible:"); found {
			return unquote(v)
		}
	}
	return ""
}
