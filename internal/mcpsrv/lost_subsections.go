package mcpsrv

import (
	"fmt"
	"strings"
)

// lostSubsections names the subsections of a section that a replacement
// drops: in old's headings, not in new's, and not named in remove. Both lists
// start with the section's own heading, which may change.
func lostSubsections(old, new []heading, remove []string) []string {
	return lostHeadings(old[1:], new[1:], remove)
}

// lostHeadings names the headings in old that are neither in new nor in
// remove. A name old holds twice must be covered twice.
func lostHeadings(old, new []heading, remove []string) []string {
	have := map[string]int{}
	for _, h := range new {
		have[headingKey(h.text)]++
	}
	for _, r := range remove {
		have[headingKey(r)]++
	}
	var lost []string
	for _, h := range old {
		k := headingKey(h.text)
		if have[k] == 0 {
			lost = append(lost, h.text)
			continue
		}
		have[k]--
	}
	return lost
}

// headingKey is how a heading named by a caller is compared.
func headingKey(name string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(name, "# ")))
}

// lostSubsectionsError refuses an edit that would delete lost. A model that
// read a section with max_chars took the cut text for all of it, sent it
// back, and deleted 10 KB of a page while reporting success (#55).
func lostSubsectionsError(section string, lost []string) error {
	return fmt.Errorf("nothing written: %q has subsections that `text` leaves out, so this edit would delete them: %s. "+
		"If you read the section with max_chars, you saw only part of it: read it again without max_chars and send all of it. "+
		"To change or rename one subsection, pass that subsection's own heading as `section`. "+
		"Only if the author asked to delete them, name each one in `remove_subsections`", section, quotedList(lost))
}

func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(quoted, ", ")
}
