package mcpsrv

import (
	"fmt"
	"strings"
)

// lostSubsections names the subsections of a section that a replacement
// drops: in old's headings, not in new's, and not named in remove. Both lists
// start with the section's own heading, which may change.
func lostSubsections(old, new []heading, remove []string) []string {
	have := map[string]int{}
	for _, h := range new[1:] {
		have[headingKey(h.text)]++
	}
	for _, r := range remove {
		have[headingKey(r)]++
	}
	var lost []string
	for _, h := range old[1:] {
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
	quoted := make([]string, len(lost))
	for i, l := range lost {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	return fmt.Errorf("nothing written: %q has subsections that `text` leaves out, so this edit would delete them: %s. "+
		"If you read the section with max_chars, you saw only part of it: read it again without max_chars and send all of it. "+
		"To change or rename one subsection, pass that subsection's own heading as `section`. "+
		"Only if the author asked to delete them, name each one in `remove_subsections`", section, strings.Join(quoted, ", "))
}
