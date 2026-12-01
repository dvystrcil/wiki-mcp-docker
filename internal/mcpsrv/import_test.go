package mcpsrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callImport(t *testing.T, sess *mcp.ClientSession, term string) importResponse {
	t.Helper()
	argsJSON, _ := json.Marshal(map[string]any{"term": term})
	res, err := sess.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "wiki_import",
		Arguments: json.RawMessage(argsJSON),
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	var out importResponse
	if err := json.Unmarshal([]byte(resultText(res)), &out); err != nil {
		t.Fatalf("decode result: %v\n%s", err, resultText(res))
	}
	return out
}

// The import webhook requires header auth. The token from
// N8N_TG_IMPORT_TOKEN must reach it in the importAuthHeader header.
func TestWikiImport_SendsAuthHeaderFromEnv(t *testing.T) {
	var gotHeader atomic.Value
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader.Store(r.Header.Get(importAuthHeader))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"not_found","tried":"Nowhere"}`))
	}))
	t.Cleanup(webhook.Close)

	t.Setenv("N8N_TG_IMPORT_URL", webhook.URL)
	t.Setenv("N8N_TG_IMPORT_TOKEN", "test-token-123")

	out := callImport(t, lookupSession(t), "Nowhere")

	if out.Status != "not_found" {
		t.Fatalf("expected the webhook's not_found to pass through, got %+v", out)
	}
	if got, _ := gotHeader.Load().(string); got != "test-token-123" {
		t.Errorf("webhook got %s=%q, want the token from N8N_TG_IMPORT_TOKEN", importAuthHeader, got)
	}
}

// Without a token the webhook would reject the call with a bare 403. Refuse
// before sending, and say which env var is missing.
func TestWikiImport_MissingTokenIsAClearErrorAndSendsNothing(t *testing.T) {
	var calls atomic.Int32
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(webhook.Close)

	t.Setenv("N8N_TG_IMPORT_URL", webhook.URL)
	t.Setenv("N8N_TG_IMPORT_TOKEN", "")

	out := callImport(t, lookupSession(t), "Nowhere")

	if out.Status != "error" {
		t.Fatalf("expected status error, got %+v", out)
	}
	if !strings.Contains(out.Message, "N8N_TG_IMPORT_TOKEN") {
		t.Errorf("error does not name the missing env var: %q", out.Message)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("webhook was called %d time(s) without a token; want 0", n)
	}
}
