package mcpsrv

import "testing"

// The nightly cluster audit (dvystrcil/homelab bin/mcp-trust-audit.py,
// SIZE_WARN_BYTES) fails on a tool description over 2000 bytes: every chat pays
// for it. wiki_write reached 2112 bytes and failed the whole audit on
// 2026-12-27 (homelab#2843), after the release. This fails in the PR instead.
func TestToolDescriptions_FitTheAuditLimit(t *testing.T) {
	const limit = 2000
	res, err := lookupSession(t).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(res.Tools) == 0 {
		t.Fatal("no tools registered, so nothing was checked")
	}
	for _, tool := range res.Tools {
		if n := len(tool.Description); n > limit {
			t.Errorf("%s: description is %d bytes, over the limit of %d", tool.Name, n, limit)
		}
	}
}
