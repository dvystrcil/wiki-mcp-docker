package mcpsrv

import "fmt"

// codeWrittenDomain holds the One Ring campaign pages. Only code writes them
// (tor-campaign-mcp and the OWUI campaign pipelines); it reads each page
// whole and drops the heading of a closed plot thread on purpose. A refusal
// there would lose a campaign save, so wiki_write lets those pages shrink.
const codeWrittenDomain = "one-ring-campaign"

// lostSections names the sections of oldBody that a rewrite of the page
// (newPage, frontmatter included) drops and remove does not name. The page
// title may change.
func lostSections(domain, oldBody, newPage string, remove []string) []string {
	if domain == codeWrittenDomain {
		return nil
	}
	newBody := newPage
	if _, rest, ok := splitFrontmatter(newPage); ok {
		newBody = rest
	}
	return lostHeadings(withoutTitle(headings(oldBody)), withoutTitle(headings(newBody)), remove)
}

// withoutTitle drops a leading level-1 heading, the page's title.
func withoutTitle(hs []heading) []heading {
	if len(hs) > 0 && hs[0].level == 1 {
		return hs[1:]
	}
	return hs
}

// lostSectionsMessage refuses a rewrite that would delete lost (#68).
func lostSectionsMessage(slug string, lost []string) string {
	return fmt.Sprintf("nothing written: the page %q has sections that `body` leaves out, so this write would delete them: %s. "+
		"If you read the page with max_chars or section, you saw only part of it: read it again in full and send all of it. "+
		"To rename a heading, call wiki_edit_section with only the new heading line as `text`; to change one section, use wiki_edit_section too. "+
		"Only if the author asked to delete or rename them in this rewrite, name each one in `remove_sections`", slug, quotedList(lost))
}
