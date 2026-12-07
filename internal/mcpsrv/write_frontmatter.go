package mcpsrv

import (
	"strings"
)

// keepFrontmatterLayout returns newBody with its frontmatter merged into
// the layout of oldRaw's frontmatter: the old key order and spelling stay,
// a value changes only where the new one differs (ignoring quotes), a key
// the new block lacks is dropped, and a key only the new block has is
// appended unless its value is empty or null. Blank lines between the
// closing "---" and the body follow the old file.
//
// Models rebuild frontmatter from wiki_lookup's JSON map, which is sorted
// and quotes values, so a one-line change came back with every
// frontmatter line moved (llm-wiki 590f42d). If either block is not plain
// one-line "key: value" pairs, or either file has no frontmatter, newBody
// is returned unchanged and ok is false.
func keepFrontmatterLayout(oldRaw, newBody string) (string, bool) {
	oldLines, oldRest, ok1 := splitFrontmatter(oldRaw)
	newLines, newRest, ok2 := splitFrontmatter(newBody)
	if !ok1 || !ok2 {
		return newBody, false
	}
	oldKV, ok1 := simplePairs(oldLines)
	newKV, ok2 := simplePairs(newLines)
	if !ok1 || !ok2 {
		return newBody, false
	}
	newVal := map[string]string{}
	for _, kv := range newKV {
		newVal[kv[0]] = kv[1]
	}
	var out []string
	seen := map[string]bool{}
	for i, kv := range oldKV {
		seen[kv[0]] = true
		v, ok := newVal[kv[0]]
		if !ok {
			continue
		}
		if unquote(v) == unquote(kv[1]) {
			out = append(out, oldLines[i])
		} else {
			out = append(out, kv[0]+": "+v)
		}
	}
	for _, kv := range newKV {
		if seen[kv[0]] {
			continue
		}
		switch strings.ToLower(unquote(kv[1])) {
		case "", "null", "~":
			continue
		}
		out = append(out, kv[0]+": "+kv[1])
	}
	lead := oldRest[:len(oldRest)-len(strings.TrimLeft(oldRest, "\n"))]
	return "---\n" + strings.Join(out, "\n") + "\n---\n" + lead + strings.TrimLeft(newRest, "\n"), true
}

// splitFrontmatter returns the lines between a leading "---" and the next
// "---" line, and the text after that closing line.
func splitFrontmatter(s string) ([]string, string, bool) {
	if !strings.HasPrefix(s, "---\n") {
		return nil, "", false
	}
	rest := s[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return nil, "", false
	}
	return strings.Split(rest[:end], "\n"), rest[end+len("\n---\n"):], true
}

// simplePairs parses lines that are each "key: value" with the key at the
// start of the line. Any other line (a list item, a comment, a blank line,
// a duplicate key) makes ok false.
func simplePairs(lines []string) ([][2]string, bool) {
	out := make([][2]string, 0, len(lines))
	seen := map[string]bool{}
	for _, l := range lines {
		i := strings.Index(l, ":")
		if i <= 0 || l[0] == '#' || l[0] == '-' {
			return nil, false
		}
		k, v := l[:i], strings.TrimSpace(l[i+1:])
		// An indented line (a continued value, a nested key) has a key
		// with leading space.
		if strings.TrimSpace(k) != k || seen[k] {
			return nil, false
		}
		if v == "" || v == "|" || v == ">" || strings.HasPrefix(v, "|") || strings.HasPrefix(v, ">") {
			return nil, false // a block value continues on the next lines
		}
		seen[k] = true
		out = append(out, [2]string{k, v})
	}
	return out, true
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		return v[1 : len(v)-1]
	}
	return v
}
