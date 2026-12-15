package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/colinwilliams91/total-recall/internal/ai"
	"github.com/colinwilliams91/total-recall/internal/cache"
	"github.com/colinwilliams91/total-recall/internal/config"
	"github.com/colinwilliams91/total-recall/internal/engine"
	"github.com/colinwilliams91/total-recall/internal/hooks"
	"github.com/colinwilliams91/total-recall/internal/recall"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func startTestDaemon(t *testing.T) (*engine.Server, *cache.Store, string) {
	t.Helper()

	t.Setenv("TR_HOME", t.TempDir())

	store, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	userCfg := config.DefaultUserConfig()
	cfg := config.Merge(&userCfg, nil)

	srv := engine.New(cfg, nil, store, nil)

	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	baseURL := fmt.Sprintf("http://localhost:%d", port)

	go srv.Serve(ln)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	})

	waitForDaemon(t, baseURL)
	return srv, store, baseURL
}

// scriptedProvider implements ai.Provider with a sequence of canned responses.
// Used by pipeline integration tests where ExtractConcepts and Synthesize each
// consume one response. Each call to Complete returns the next response in order
// (meticulously tracked with a mutex for concurrent-access safety).
type scriptedProvider struct {
	mu        sync.Mutex
	responses []string
	calls     int
	lastReq   ai.CompletionRequest
}

func (m *scriptedProvider) Complete(_ context.Context, req ai.CompletionRequest) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastReq = req
	if m.calls >= len(m.responses) {
		return "", nil
	}
	resp := m.responses[m.calls]
	m.calls++
	return resp, nil
}

// startTestDaemonWithPipeline starts a daemon wired with a provider (and
// optionally a recallEngine built from the store the daemon will use), enabling
// the async pipeline to fire on hook POSTs. makeRecall receives the store and
// returns the recall engine; pass nil for no recall engine (concepts saved but
// no question synthesized).
func startTestDaemonWithPipeline(t *testing.T, provider ai.Provider, makeRecall func(*cache.Store) *recall.Engine) (*engine.Server, *cache.Store, string) {
	t.Helper()

	t.Setenv("TR_HOME", t.TempDir())

	store, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	userCfg := config.DefaultUserConfig()
	cfg := config.Merge(&userCfg, nil)

	var recallEngine *recall.Engine
	if makeRecall != nil {
		recallEngine = makeRecall(store)
	}

	srv := engine.New(cfg, provider, store, recallEngine)

	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	baseURL := fmt.Sprintf("http://localhost:%d", port)

	go srv.Serve(ln)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	})

	waitForDaemon(t, baseURL)
	return srv, store, baseURL
}

func waitForDaemon(t *testing.T, baseURL string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(baseURL + "/health")
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("daemon did not start within 3s")
}

func mustGET(t *testing.T, baseURL, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(baseURL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return resp
}

func mustPOST(t *testing.T, baseURL, path string, body []byte) *http.Response {
	t.Helper()
	resp, err := http.Post(baseURL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return resp
}

func TestDaemonHealth(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/health")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var health struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("expected status ok, got %q", health.Status)
	}
}

func TestDaemonHookPreCommit(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	body := `{"hook":"pre-commit","repo":"/tmp/test","branch":"main","timestamp":"2026-01-01T00:00:00Z","payload":{"diff":"+ test"}}`
	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(body))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	var hookResp engine.HookResponse
	if err := json.NewDecoder(resp.Body).Decode(&hookResp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if hookResp.Status != "received" {
		t.Fatalf("expected status received, got %q", hookResp.Status)
	}
}

func TestDaemonHookInvalidJSON(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(`not json`))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestRecallNextEmpty(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
}

func TestRecallNextWithQuestion(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "What does DRY stand for?",
		[]cache.Choice{
			{Text: "Don't Repeat Yourself", IsCorrect: true, Position: 0},
			{Text: "Don't Run Yaks", IsCorrect: false, Position: 1},
			{Text: "Digital Repository YAML", IsCorrect: false, Position: 2},
			{Text: "Deferred Runtime Yielding", IsCorrect: false, Position: 3},
		}, "", nil); err != nil {
		t.Fatalf("seed question: %v", err)
	}

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var result struct {
		ID       int64    `json:"id"`
		Question string   `json:"question"`
		Choices  []string `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.ID == 0 {
		t.Fatal("expected non-zero id")
	}
	if result.Question != "What does DRY stand for?" {
		t.Fatalf("expected DRY question, got %q", result.Question)
	}
	if len(result.Choices) != 4 {
		t.Fatalf("expected 4 choices, got %d", len(result.Choices))
	}
}

func TestRecallNextIdempotent(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "single question",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	r1 := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on first call, got %d", r1.StatusCode)
	}
	r1.Body.Close()

	r2 := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on second call, got %d", r2.StatusCode)
	}
}

func TestRecallAnswer(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "answerable question",
		[]cache.Choice{
			{Text: "choice a", IsCorrect: true, Position: 0},
			{Text: "choice b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var question struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&question); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()

	answerBody := fmt.Sprintf(`{"id":%d,"selected_index":0}`, question.ID)
	r2 := mustPOST(t, baseURL, "/recall/select", []byte(answerBody))
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", r2.StatusCode)
	}
	var answerResp struct {
		Ok bool `json:"ok"`
	}
	if err := json.NewDecoder(r2.Body).Decode(&answerResp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !answerResp.Ok {
		t.Fatal("expected ok:true")
	}
}

func TestRecallAnswerSkip(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "skippable question",
		[]cache.Choice{
			{Text: "x", IsCorrect: true, Position: 0},
			{Text: "y", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var q struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()

	skipBody := fmt.Sprintf(`{"id":%d,"skip":true}`, q.ID)
	r2 := mustPOST(t, baseURL, "/recall/select", []byte(skipBody))
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", r2.StatusCode)
	}
	var answerResp struct {
		Ok bool `json:"ok"`
	}
	if err := json.NewDecoder(r2.Body).Decode(&answerResp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !answerResp.Ok {
		t.Fatal("expected ok:true")
	}
}

func TestMCPEndpoint(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/mcp/")
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		t.Fatal("MCP endpoint returned 404 — expected 200 or 400")
	}
}

func TestMCPEndpointContentType(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/mcp/")
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		t.Fatal("expected Content-Type header on MCP response")
	}
}

func TestDaemonAllHookEndpoints(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	hookTypes := []string{"/hooks/pre-commit", "/hooks/commit-msg", "/hooks/pre-push"}
	body := `{"hook":"test","repo":"/tmp/test","branch":"main","timestamp":"2026-01-01T00:00:00Z","payload":{"diff":"+ test"}}`
	for _, hook := range hookTypes {
		resp := mustPOST(t, baseURL, hook, []byte(body))
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: expected 202, got %d", hook, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestDaemonHealthJSONContentType(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/health")
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected application/json Content-Type, got %q", ct)
	}
}

func TestRecallAnswerInvalidBody(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustPOST(t, baseURL, "/recall/select", []byte(`not json`))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestRecallNextRepoScoped(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/x", "main", "X's question",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed for repo X: %v", err)
	}

	rY := mustGET(t, baseURL, "/recall/next?repo=/repo/y&branch=main")
	defer rY.Body.Close()
	if rY.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 for repo Y (no questions), got %d", rY.StatusCode)
	}

	rX := mustGET(t, baseURL, "/recall/next?repo=/repo/x&branch=main")
	defer rX.Body.Close()
	if rX.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for repo X, got %d", rX.StatusCode)
	}
	var result struct {
		Question string `json:"question"`
	}
	if err := json.NewDecoder(rX.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Question != "X's question" {
		t.Fatalf("expected X's question, got %q", result.Question)
	}
}

// ── alias routes (concept-provenance) ────────────────────────────────────────

// Task 6.1: POST /alias/add with a nonexistent target is rejected with the
// store's explicit dangling-target error.
func TestAliasAddRouteRejectsDanglingTarget(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	_ = store

	resp := mustPOST(t, baseURL, "/alias/add", []byte(`{"alias":"golang_interfaces","target":"never_minted"}`))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for dangling target, got %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if !strings.Contains(body["error"], "no registry identity") {
		t.Fatalf("expected explicit dangling-target error, got %q", body["error"])
	}
}

// Task 6.1: a valid alias add is accepted, rows enable resolution in a
// subsequent Save call, and alias/list returns the mappings ordered by alias.
func TestAliasAddRouteAcceptsValidAndEnablesResolution(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	// Mint the target identity through a real sighting.
	if err := store.Save(ctx, "/repo/test", "main", []cache.Fingerprint{
		{Concept: "go interfaces", Slug: "go_interfaces", Source: "code", Weight: 0.9},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustPOST(t, baseURL, "/alias/add", []byte(`{"alias":"golang_interfaces","target":"go_interfaces"}`))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid alias add, got %d", resp.StatusCode)
	}

	// An alias row enables resolution in a subsequent Save: sighting under
	// the alias lands on the target identity.
	if err := store.Save(ctx, "/repo/test", "feat", []cache.Fingerprint{
		{Concept: "alias sighting", Slug: "golang_interfaces", Source: "code", Weight: 0.5},
	}); err != nil {
		t.Fatalf("Save under alias: %v", err)
	}
	recent, err := store.Recent(ctx, "/repo/test", "feat", 10)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(recent) != 1 || recent[0].Slug != "go_interfaces" {
		t.Fatalf("expected sighting resolved to target identity, got %+v", recent)
	}

	// List returns the mappings, ordered by alias.
	listResp := mustGET(t, baseURL, "/alias/list")
	defer func() { _ = listResp.Body.Close() }()
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for alias/list, got %d", listResp.StatusCode)
	}
	var list struct {
		Aliases []struct {
			Alias  string `json:"alias"`
			Target string `json:"target"`
		} `json:"aliases"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&list); err != nil {
		t.Fatalf("decode alias/list: %v", err)
	}
	if len(list.Aliases) != 1 || list.Aliases[0].Alias != "golang_interfaces" || list.Aliases[0].Target != "go_interfaces" {
		t.Fatalf("unexpected alias listing: %+v", list.Aliases)
	}
}

// alias invalid-shape rejection rides the same route (task 6.1).
func TestAliasAddRouteRejectsMalformedAlias(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	_ = store
	ctx := context.Background()
	if err := store.Save(ctx, "/repo/test", "main", []cache.Fingerprint{
		{Concept: "real", Slug: "real_concept", Source: "code", Weight: 1.0},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustPOST(t, baseURL, "/alias/add", []byte(`{"alias":"not a slug","target":"real_concept"}`))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed alias, got %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if !strings.Contains(body["error"], "[a-z0-9_]+") {
		t.Fatalf("expected shape-validation error, got %q", body["error"])
	}
}

// ── 10. Pipeline integration tests (repo-tagging invariants) ─────────────────

// hookBody builds a hook envelope JSON string with the given repo and diff.
func hookBody(repo, diff string) string {
	return fmt.Sprintf(`{"hook":"pre-commit","repo":%q,"branch":"main","timestamp":"2026-01-01T00:00:00Z","payload":{"diff":%q}}`, repo, diff)
}

// waitForConcepts polls store.Recent until it returns at least n concepts for repo
// or fails the test after a 3s deadline. The pipeline runs asynchronously so the
// store write completes after the hook POST returns 202.
func waitForConcepts(t *testing.T, store *cache.Store, repo string, n int) []cache.ConceptRow {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		recent, err := store.Recent(ctx, repo, "main", 10)
		if err != nil {
			t.Fatalf("Recent poll: %v", err)
		}
		if len(recent) >= n {
			return recent
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d concepts for repo %q", n, repo)
	return nil
}

// waitForUndeliveredQuestion polls store.PeekNextQuestion until it returns a
// non-nil question for repo or fails after 3s.
func waitForUndeliveredQuestion(t *testing.T, store *cache.Store, repo string) *cache.StoredQuestion {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		q, err := store.PeekNextQuestion(ctx, repo, "main")
		if err != nil {
			t.Fatalf("Peek poll: %v", err)
		}
		if q != nil {
			return q
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for undelivered question for repo %q", repo)
	return nil
}

// Task 10.1: runPipeline persists concepts tagged with env.Repo.
func TestPipelineSavesConceptsTaggedWithRepo(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"cached-connection","slug":"cached_connection","source":"code","weight":1.0}]`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, nil)

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func foo() {}")))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	recent := waitForConcepts(t, store, "/repo/test", 1)
	if recent[0].Concept != "cached-connection" {
		t.Fatalf("expected cached-connection, got %q", recent[0].Concept)
	}

	wrongRecent, err := store.Recent(context.Background(), "/wrong/repo", "main", 10)
	if err != nil {
		t.Fatalf("Recent for wrong repo: %v", err)
	}
	if len(wrongRecent) != 0 {
		t.Fatalf("expected 0 concepts for /wrong/repo (cross-repo leak), got %d", len(wrongRecent))
	}
}

// Task 10.2: runPipeline synthesizes and saves questions tagged with env.Repo.
func TestPipelineSavesQuestionsTaggedWithRepo(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"retry-pattern","slug":"retry_pattern","source":"code","weight":0.9}]`,
		`{"question":"What is a retry pattern?","choices":["Option A","Option B"],"correct_index":0}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func retry() {}")))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	q := waitForUndeliveredQuestion(t, store, "/repo/test")
	if q.Question != "What is a retry pattern?" {
		t.Fatalf("expected synthesized question, got %q", q.Question)
	}

	wrongQ, err := store.PeekNextQuestion(context.Background(), "/wrong/repo", "main")
	if err != nil {
		t.Fatalf("Peek for wrong repo: %v", err)
	}
	if wrongQ != nil {
		t.Fatalf("expected no question for /wrong/repo (cross-repo leak), got %+v", wrongQ)
	}
}

// Task 4.2 (concept-provenance): the concept batch fed through SynthesisContext
// rides into SaveQuestion as question_concepts provenance rows — the same tx
// as the question/choices/queued-event.
func TestPipelineSavesProvenanceWithQuestion(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"retry-pattern","slug":"retry_pattern","source":"code","weight":0.9},{"concept":"jitter","slug":"jitter_backoff","source":"code","weight":0.8}]`,
		`{"question":"What is a retry pattern?","choices":["Option A","Option B"],"correct_index":0}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func retry() {}")))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	q := waitForUndeliveredQuestion(t, store, "/repo/test")

	// The question carries N provenance rows matching the N fed concepts —
	// the store feed is the synthesis feed, so count == number of sightings.
	db := openRawDB(t)
	var n int
	if err := db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM question_concepts WHERE question_id = ?`, q.ID).Scan(&n); err != nil {
		t.Fatalf("provenance count: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 provenance rows (one per fed concept), got %d", n)
	}
	var slugs []any
	rows, err := db.QueryContext(context.Background(),
		`SELECT slug, weight FROM question_concepts WHERE question_id = ? ORDER BY id`, q.ID)
	if err != nil {
		t.Fatalf("provenance rows: %v", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var slug string
		var weight float64
		if err := rows.Scan(&slug, &weight); err != nil {
			t.Fatalf("scan provenance: %v", err)
		}
		if weight <= 0 || weight > 1 {
			t.Fatalf("expected weight snapshot (0, 1], got %f", weight)
		}
		slugs = append(slugs, slug)
	}
	if len(slugs) != 2 {
		t.Fatalf("expected 2 provenance slugs, got %v", slugs)
	}
}

// Task 4.2 (concept-provenance): a failed synthesis (nil, nil) writes no
// question and no provenance rows.
func TestPipelineFailedSynthesisLeavesNoProvenance(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"retry-pattern","slug":"retry_pattern","source":"code","weight":0.9}]`,
		`this is not the JSON contract at all`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func retry() {}")))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		depth, err := store.QueueDepth(context.Background(), "/repo/test", "main")
		if err != nil {
			t.Fatalf("QueueDepth: %v", err)
		}
		if depth != 0 {
			t.Fatal("expected zero queued questions (failed synthesis)")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Allow registry/first-seen rows (Save completed) but prove no question
	// row and no provenance row exist.
	db := openRawDB(t)
	var questions, provenance int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM questions`).Scan(&questions); err != nil {
		t.Fatalf("count questions: %v", err)
	}
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM question_concepts`).Scan(&provenance); err != nil {
		t.Fatalf("count provenance: %v", err)
	}
	if questions != 0 || provenance != 0 {
		t.Fatalf("expected no question/provenance rows after failed synthesis (questions=%d, provenance=%d)",
			questions, provenance)
	}
}

// Task 3.4: a daemon whose recall engine was built with difficulty "adaptive"
// must inject a concrete difficulty directive into the synthesis prompt — the
// literal "adaptive" never reaches the model.
func TestPipelineAdaptiveConfigResolvesConcreteDifficulty(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"retry-pattern","slug":"retry_pattern","source":"code","weight":0.9},{"concept":"jitter","slug":"jitter_backoff","source":"code","weight":0.8},{"concept":"circuit-breaker","slug":"circuit_breaker","source":"code","weight":0.7}]`,
		`{"question":"What is a retry pattern?","choices":["Option A","Option B"],"correct_index":0}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig() // difficulty: adaptive
		return recall.New(provider, s, &userCfg.Recall)
	})

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func retry() {}")))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	waitForUndeliveredQuestion(t, store, "/repo/test")

	provider.mu.Lock()
	defer provider.mu.Unlock()
	synthReq := provider.lastReq
	if strings.Contains(synthReq.System, "adaptive") {
		t.Fatalf("expected literal adaptive to never reach the prompt, got %q", synthReq.System)
	}
	if !strings.Contains(synthReq.System, "hard") {
		t.Fatalf("expected resolved concrete difficulty (hard, high-cluster) in system turn, got %q", synthReq.System)
	}
}

// Empty-queue dequeue returns 204 (the wire-level signal). The prior
// "repo-move advisory" log line was removed — it fired on every empty-queue
// poll (torec ask polls every 400ms for 15s, producing ~37 log lines per
// invocation). The 204 response is the only signal the client needs.
func TestRecallNextEmptyQueueReturns204(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	resp := mustGET(t, baseURL, "/recall/next?repo=/moved/repo&branch=main")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
}

// Task 10.4: POST /recall/answer?repo=… is accepted without error (symmetry).
func TestRecallAnswerAcceptsRepoParam(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "repo-param-symmetry q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	var q struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		t.Fatalf("decode next: %v", err)
	}
	resp.Body.Close()

	body := fmt.Sprintf(`{"id":%d,"selected_index":0}`, q.ID)
	r := mustPOST(t, baseURL, "/recall/select?repo=/any/repo&feedback=false", []byte(body))
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with repo param, got %d", r.StatusCode)
	}
	var result struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.OK {
		t.Fatal("expected ok:true")
	}
}

// TestRecallNextBranchIsolation adds an analog to TestRecallNextRepoScoped
// for branch-isolation: queueing under (repo, branch-A) and dequeueing under
// (repo, branch-B) must return 204.
func TestRecallNextBranchIsolation(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/x", "feature-A", "feature-A's q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rWrongBranch := mustGET(t, baseURL, "/recall/next?repo="+url.QueryEscape("/repo/x")+"&branch=main")
	defer rWrongBranch.Body.Close()
	if rWrongBranch.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 for wrong branch, got %d", rWrongBranch.StatusCode)
	}

	rRight := mustGET(t, baseURL, "/recall/next?repo="+url.QueryEscape("/repo/x")+"&branch=feature-A")
	defer rRight.Body.Close()
	if rRight.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for correct branch, got %d", rRight.StatusCode)
	}
	var result struct {
		Question string `json:"question"`
	}
	if err := json.NewDecoder(rRight.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Question != "feature-A's q" {
		t.Fatalf("expected feature-A's q, got %q", result.Question)
	}
}

// TestPipelineSavesConceptsTaggedWithBranch extends the repo-tagging test to
// also assert that the branch column is populated by the pipeline.
func TestPipelineSavesConceptsTaggedWithBranch(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"branch-isolation-concept","slug":"branch_isolation_concept","source":"code","weight":1.0}]`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, nil)

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/branch-test", "+ func branchIsolation() {}")))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	// waitForConcepts takes the legacy 3-arg (repo) signature; assert branch
	// isolation directly via store.Recent.
	ctx := context.Background()
	deadline := time.Now().Add(3 * time.Second)
	var found bool
	for time.Now().Before(deadline) {
		recent, err := store.Recent(ctx, "/repo/branch-test", "main", 10)
		if err != nil {
			t.Fatalf("Recent: %v", err)
		}
		if len(recent) >= 1 {
			found = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatalf("timed out waiting for concept on (repo=/repo/branch-test, branch=main)")
	}

	// Cross-branch leak check: querying the same repo with a different branch
	// must return zero rows.
	wrongBranch, err := store.Recent(ctx, "/repo/branch-test", "feature-X", 10)
	if err != nil {
		t.Fatalf("Recent for wrong branch: %v", err)
	}
	if len(wrongBranch) != 0 {
		t.Fatalf("expected 0 concepts for branch=feature-X (cross-branch leak), got %d", len(wrongBranch))
	}
}

// TestRecallStaleEndpoint exercises GET /recall/stale?repo=<path>. The
// handler returns 400 on missing repo, 200 with an empty map when no stale
// questions, and 200 with per-branch counts when there are pending
// undelivered questions.
func TestRecallStaleEndpoint(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)

	// 400 when repo is missing.
	rBad := mustGET(t, baseURL, "/recall/stale")
	defer rBad.Body.Close()
	if rBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 with missing repo, got %d", rBad.StatusCode)
	}

	// 200 with empty branches when no pending questions.
	rEmpty := mustGET(t, baseURL, "/recall/stale?repo="+url.QueryEscape("/repo/stale-test"))
	defer rEmpty.Body.Close()
	if rEmpty.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with empty branches, got %d", rEmpty.StatusCode)
	}
	var emptyResult struct {
		Repo     string         `json:"repo"`
		Branches map[string]int `json:"branches"`
	}
	if err := json.NewDecoder(rEmpty.Body).Decode(&emptyResult); err != nil {
		t.Fatalf("decode empty: %v", err)
	}
	if emptyResult.Repo != "/repo/stale-test" {
		t.Fatalf("expected repo %q, got %q", "/repo/stale-test", emptyResult.Repo)
	}
	if len(emptyResult.Branches) != 0 {
		t.Fatalf("expected empty branches, got %v", emptyResult.Branches)
	}

	// Seed pending questions on two branches.
	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/stale-test", "feature-A", "stale A1",
		[]cache.Choice{
			{Text: "x", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed A1: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/stale-test", "feature-A", "stale A2",
		[]cache.Choice{
			{Text: "x", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed A2: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/stale-test", "bugfix-B", "stale B1",
		[]cache.Choice{
			{Text: "x", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed B1: %v", err)
	}

	// 200 with per-branch counts.
	rFull := mustGET(t, baseURL, "/recall/stale?repo="+url.QueryEscape("/repo/stale-test"))
	defer rFull.Body.Close()
	if rFull.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with stale counts, got %d", rFull.StatusCode)
	}
	var fullResult struct {
		Repo     string         `json:"repo"`
		Branches map[string]int `json:"branches"`
	}
	if err := json.NewDecoder(rFull.Body).Decode(&fullResult); err != nil {
		t.Fatalf("decode full: %v", err)
	}
	if fullResult.Branches["feature-A"] != 2 {
		t.Fatalf("expected feature-A count 2, got %d (all: %v)", fullResult.Branches["feature-A"], fullResult.Branches)
	}
	if fullResult.Branches["bugfix-B"] != 1 {
		t.Fatalf("expected bugfix-B count 1, got %d (all: %v)", fullResult.Branches["bugfix-B"], fullResult.Branches)
	}
	if _, ok := fullResult.Branches["main"]; ok {
		t.Fatalf("expected no entry for main (zero count omitted), got branches: %v", fullResult.Branches)
	}

	// Cross-repo isolation: a different repo must not see these counts.
	rOther := mustGET(t, baseURL, "/recall/stale?repo="+url.QueryEscape("/other/repo"))
	defer rOther.Body.Close()
	var otherResult struct {
		Branches map[string]int `json:"branches"`
	}
	if err := json.NewDecoder(rOther.Body).Decode(&otherResult); err != nil {
		t.Fatalf("decode other: %v", err)
	}
	if len(otherResult.Branches) != 0 {
		t.Fatalf("expected empty branches for unrelated repo, got %v", otherResult.Branches)
	}
}

// ── MCP helpers ──────────────────────────────────────────────────────────────

// mcpSession connects an MCP client to the test daemon's /mcp/ endpoint and
// returns the initialized session. The session is closed via t.Cleanup.
func mcpSession(t *testing.T, baseURL string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             baseURL + "/mcp/",
		HTTPClient:           &http.Client{Timeout: 5 * time.Second},
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

// toolText extracts the text content from a CallToolResult.
func toolText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected non-empty content from tool call")
	}
	tc, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected *mcp.TextContent, got %T", result.Content[0])
	}
	return tc.Text
}

// seedAndClaim saves a question, claims it via GET /recall/next, and returns the ID.
func seedAndClaim(t *testing.T, store *cache.Store, baseURL, question string, choices []string, correctIndex int) int64 {
	t.Helper()
	ctx := context.Background()
	cacheChoices := make([]cache.Choice, len(choices))
	for i, text := range choices {
		cacheChoices[i] = cache.Choice{
			Text:      text,
			IsCorrect: i == correctIndex,
			Position:  i,
		}
	}
	if err := store.SaveQuestion(ctx, "/repo/test", "main", question, cacheChoices, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}
	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	defer resp.Body.Close()
	var q struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		t.Fatalf("decode next: %v", err)
	}
	if q.ID == 0 {
		t.Fatal("expected non-zero question ID")
	}
	return q.ID
}

// ── 4C HTTP integration tests ────────────────────────────────────────────────

func TestRecallAnswerWithFeedbackTrue(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	id := seedAndClaim(t, store, baseURL, "feedback-true q", []string{"a", "b"}, 0)

	body := fmt.Sprintf(`{"id":%d,"selected_index":0}`, id)
	resp := mustPOST(t, baseURL, "/recall/select?feedback=true", []byte(body))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, field := range []string{"correct", "correct_answer", "feedback"} {
		if _, ok := result[field]; !ok {
			t.Fatalf("expected %q field in response, got %v", field, result)
		}
	}
}

func TestRecallAnswerCorrectEvaluation(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	id := seedAndClaim(t, store, baseURL, "correct eval q", []string{"right", "wrong"}, 0)

	body := fmt.Sprintf(`{"id":%d,"selected_index":0}`, id)
	resp := mustPOST(t, baseURL, "/recall/select?feedback=true", []byte(body))
	defer resp.Body.Close()

	var result struct {
		Correct bool `json:"correct"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.Correct {
		t.Fatal("expected correct true")
	}
}

func TestRecallAnswerIncorrectEvaluation(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	id := seedAndClaim(t, store, baseURL, "incorrect eval q", []string{"right", "wrong"}, 0)

	body := fmt.Sprintf(`{"id":%d,"selected_index":1}`, id)
	resp := mustPOST(t, baseURL, "/recall/select?feedback=true", []byte(body))
	defer resp.Body.Close()

	var result struct {
		Correct     bool   `json:"correct"`
		CorrectText string `json:"correct_answer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Correct {
		t.Fatal("expected correct false")
	}
	if result.CorrectText != "right" {
		t.Fatalf("expected correct_text %q, got %q", "right", result.CorrectText)
	}
}

func TestRecallAnswerOutOfRange(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	id := seedAndClaim(t, store, baseURL, "out-of-range q", []string{"a", "b", "c"}, 0)

	body := fmt.Sprintf(`{"id":%d,"selected_index":99}`, id)
	resp := mustPOST(t, baseURL, "/recall/select?feedback=true", []byte(body))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	var result struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Error != "selected_index out of range" {
		t.Fatalf("expected error %q, got %q", "selected_index out of range", result.Error)
	}
}

func TestRecallAnswerUnknownID(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)

	body := `{"id":99999,"selected_index":0}`
	resp := mustPOST(t, baseURL, "/recall/select?feedback=true", []byte(body))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

// ── 4C MCP integration tests ─────────────────────────────────────────────────

func TestMCPRecallNextWithholdsCorrectIndex(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/test", "main", "mcp next q",
		[]cache.Choice{
			{Text: "a", IsCorrect: false, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
			{Text: "c", IsCorrect: true, Position: 2},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	session := mcpSession(t, baseURL)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall_next",
		Arguments: map[string]any{
			"repo":   "/repo/test",
			"branch": "main",
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, result)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	// The correctness key MUST NOT be in the delivery response — it is
	// withheld until after the user submits via recall_select (delivery leak
	// fix; see design.md Decision "wire contract — full break").
	if _, present := m["correct_index"]; present {
		t.Fatal("correct_index MUST NOT be in the delivery response (delivery leak)")
	}
	// The question_type discriminator is now delivered.
	if m["question_type"] != "multiple_choice" {
		t.Fatalf("expected question_type=multiple_choice, got %v", m["question_type"])
	}
	// The choices are still delivered (the user needs them to pick).
	choices, ok := m["choices"].([]any)
	if !ok || len(choices) != 3 {
		t.Fatalf("expected 3 choices in delivery, got %v", m["choices"])
	}
}

func TestMCPRecallAnswerReturnsCorrectness(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/test", "main", "mcp answer q",
		[]cache.Choice{
			{Text: "right", IsCorrect: true, Position: 0},
			{Text: "wrong", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	session := mcpSession(t, baseURL)

	nextResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall_next",
		Arguments: map[string]any{
			"repo":   "/repo/test",
			"branch": "main",
		},
	})
	if err != nil {
		t.Fatalf("CallTool recall_next: %v", err)
	}
	var next map[string]any
	json.Unmarshal([]byte(toolText(t, nextResult)), &next)
	id := int64(next["id"].(float64))

	answerResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_select",
		Arguments: map[string]any{"id": id, "selected_index": 0, "skip": false},
	})
	if err != nil {
		t.Fatalf("CallTool recall_select: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, answerResult)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	// feedback is part of the canonical submit-response shape (issue #33):
	// the MCP payload matches REST /recall/select, with feedback null on
	// the MCP path (agents explain themselves per recall_workflow).
	for _, field := range []string{"ok", "correct", "correct_index", "correct_answer", "feedback"} {
		if _, ok := m[field]; !ok {
			t.Fatalf("expected %q field in MCP response, got %v", field, m)
		}
	}
	if v, present := m["feedback"]; !present || v != nil {
		t.Fatalf("expected feedback null on the MCP path, got %v", m["feedback"])
	}
	if m["correct"] != true {
		t.Fatalf("expected correct true, got %v", m["correct"])
	}
}

func TestMCPRecallAnswerSkip(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/test", "main", "mcp skip q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	session := mcpSession(t, baseURL)

	nextResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall_next",
		Arguments: map[string]any{
			"repo":   "/repo/test",
			"branch": "main",
		},
	})
	if err != nil {
		t.Fatalf("CallTool recall_next: %v", err)
	}
	var next map[string]any
	json.Unmarshal([]byte(toolText(t, nextResult)), &next)
	id := int64(next["id"].(float64))

	skipResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_select",
		Arguments: map[string]any{"id": id, "selected_index": 0, "skip": true},
	})
	if err != nil {
		t.Fatalf("CallTool recall_select skip: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, skipResult)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m["ok"] != true {
		t.Fatalf("expected ok true, got %v", m["ok"])
	}
}

func TestRecallRecentEnriched(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	// Answer one question correctly (terminal-style with feedback).
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "recent-correct",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed q1: %v", err)
	}
	q1, err := store.NextQuestion(ctx, "/repo/test", "main", "test")
	if err != nil {
		t.Fatalf("claim q1: %v", err)
	}
	if err := store.SubmitSelection(ctx, q1.ID, []int64{q1.Choices[0].ID}, "Nice!"); err != nil {
		t.Fatalf("answer q1: %v", err)
	}

	// Skip one question.
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "recent-skip",
		[]cache.Choice{
			{Text: "x", IsCorrect: true, Position: 0},
			{Text: "y", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed q2: %v", err)
	}
	q2, err := store.NextQuestion(ctx, "/repo/test", "main", "test")
	if err != nil {
		t.Fatalf("claim q2: %v", err)
	}
	if err := store.SkipQuestion(ctx, q2.ID); err != nil {
		t.Fatalf("skip q2: %v", err)
	}

	session := mcpSession(t, baseURL)
	rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "recall://recent?repo=" + url.QueryEscape("/repo/test") + "&branch=main"})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(rr.Contents) == 0 {
		t.Fatal("expected non-empty resource contents")
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(rr.Contents[0].Text), &rows); err != nil {
		t.Fatalf("parse recent: %v", err)
	}
	// recall://recent uses RecentAnswered — skip is EXCLUDED. The new schema
	// separates RecentAnswered (terminal answered only) from RecentSkipped.
	if len(rows) != 1 {
		t.Fatalf("expected 1 row (skip excluded by RecentAnswered), got %d", len(rows))
	}

	row := rows[0]
	byQuestion := row["question"].(string)
	if byQuestion != "recent-correct" {
		t.Fatalf("expected recent-correct row, got %q", byQuestion)
	}
	// New wire shape: correct_index is the engine's key, selected_indices is
	// the user's pick (plural for forward-compat with multi-select).
	if row["correct_index"] == nil {
		t.Fatal("expected correct_index in recent-correct row")
	}
	selIdx, ok := row["selected_indices"].([]any)
	if !ok || len(selIdx) != 1 || selIdx[0] != float64(0) {
		t.Fatalf("expected selected_indices=[0], got %v", row["selected_indices"])
	}
	if row["feedback"] == nil {
		t.Fatal("expected feedback non-nil in recent-correct row")
	}
	if row["status"] != "answered" {
		t.Fatalf("expected status=answered, got %v", row["status"])
	}
}

// ── 10. MCP repo-scoped tests ─────────────────────────────────────────────────

// Task 10.5: recall_next with Repo field returns repo X's question and skips Y.
func TestMCPRecallNextRepoScoped(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/x", "main", "X's MCP question",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed X: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/y", "main", "Y's MCP question",
		[]cache.Choice{
			{Text: "c", IsCorrect: true, Position: 0},
			{Text: "d", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed Y: %v", err)
	}

	session := mcpSession(t, baseURL)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_next",
		Arguments: map[string]any{"repo": "/repo/x", "branch": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, result)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m["question"] != "X's MCP question" {
		t.Fatalf("expected X's question, got %v", m["question"])
	}

	yDepth, err := store.QueueDepth(ctx, "/repo/y", "main")
	if err != nil {
		t.Fatalf("QueueDepth for Y: %v", err)
	}
	if yDepth != 1 {
		t.Fatalf("expected Y depth 1 (untouched), got %d", yDepth)
	}
}

// Task 10.6: recall_status with Repo field scopes QueueDepth.
func TestMCPRecallStatusRepoScoped(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/x", "main", "X depth q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed X: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/y", "main", "Y depth q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed Y: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/y", "main", "Y depth q2",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
		}, "", nil); err != nil {
		t.Fatalf("seed Y2: %v", err)
	}

	session := mcpSession(t, baseURL)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_status",
		Arguments: map[string]any{"repo": "/repo/x", "branch": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, result)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m["queue_depth"] != float64(1) {
		t.Fatalf("expected queue_depth 1 for repo X, got %v", m["queue_depth"])
	}
}

// Task 10.7: recall_answer accepts the optional Repo field (ID-keyed, but plumbing asserted).
func TestMCPRecallAnswerAcceptsRepoField(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/x", "main", "MCP repo answer q",
		[]cache.Choice{
			{Text: "right", IsCorrect: true, Position: 0},
			{Text: "wrong", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	session := mcpSession(t, baseURL)

	nextResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_next",
		Arguments: map[string]any{"repo": "/repo/x", "branch": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool recall_next: %v", err)
	}
	var next map[string]any
	json.Unmarshal([]byte(toolText(t, nextResult)), &next)
	id := int64(next["id"].(float64))

	answerResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_select",
		Arguments: map[string]any{"id": id, "selected_index": 0, "skip": false, "repo": "/repo/x", "branch": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool recall_select with repo: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(toolText(t, answerResult)), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m["ok"] != true {
		t.Fatalf("expected ok true, got %v", m["ok"])
	}
	if m["correct"] != true {
		t.Fatalf("expected correct true, got %v", m["correct"])
	}
}

// Task 10.8: recall://queue?repo=/repo/x scopes QueueDepth and PeekNextQuestion.
func TestMCPQueueResourceRepoScoped(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/x", "main", "X queue q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed X: %v", err)
	}
	if err := store.SaveQuestion(ctx, "/repo/y", "main", "Y queue q",
		[]cache.Choice{
			{Text: "c", IsCorrect: true, Position: 0},
			{Text: "d", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed Y: %v", err)
	}

	session := mcpSession(t, baseURL)
	rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "recall://queue?repo=" + url.QueryEscape("/repo/x") + "&branch=main"})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(rr.Contents) == 0 {
		t.Fatal("expected non-empty resource contents")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(rr.Contents[0].Text), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m["depth"] != float64(1) {
		t.Fatalf("expected depth 1 for repo X, got %v", m["depth"])
	}
	next, ok := m["next"].(map[string]any)
	if !ok {
		t.Fatalf("expected next object, got %v", m["next"])
	}
	if next["question"] != "X queue q" {
		t.Fatalf("expected X queue q, got %v", next["question"])
	}
}

// Task 10.9: recall://recent?repo=/repo/x scopes RecentAnswered.
func TestMCPRecentResourceRepoScoped(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	// Answer one question for repo X.
	if err := store.SaveQuestion(ctx, "/repo/x", "main", "X answered q",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed X: %v", err)
	}
	qX, err := store.NextQuestion(ctx, "/repo/x", "main", "test")
	if err != nil {
		t.Fatalf("claim X: %v", err)
	}
	if err := store.SubmitSelection(ctx, qX.ID, []int64{qX.Choices[0].ID}, ""); err != nil {
		t.Fatalf("answer X: %v", err)
	}

	// Answer one question for repo Y.
	if err := store.SaveQuestion(ctx, "/repo/y", "main", "Y answered q",
		[]cache.Choice{
			{Text: "c", IsCorrect: true, Position: 0},
			{Text: "d", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed Y: %v", err)
	}
	qY, err := store.NextQuestion(ctx, "/repo/y", "main", "test")
	if err != nil {
		t.Fatalf("claim Y: %v", err)
	}
	if err := store.SubmitSelection(ctx, qY.ID, []int64{qY.Choices[0].ID}, ""); err != nil {
		t.Fatalf("answer Y: %v", err)
	}

	session := mcpSession(t, baseURL)
	rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "recall://recent?repo=" + url.QueryEscape("/repo/x") + "&branch=main"})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(rr.Contents) == 0 {
		t.Fatal("expected non-empty resource contents")
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(rr.Contents[0].Text), &rows); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row for repo X, got %d", len(rows))
	}
	if rows[0]["question"] != "X answered q" {
		t.Fatalf("expected X answered q, got %v", rows[0]["question"])
	}
}

func TestRepoInstallsIntoCommonGitdirInWorktree(t *testing.T) {
	tmpDir := t.TempDir()
	mainDir := filepath.Join(tmpDir, "main-repo")
	worktreeDir := filepath.Join(tmpDir, "worktree")

	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatalf("mkdir main: %v", err)
	}

	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@test"},
		{"config", "user.name", "test"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = mainDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	cmd := exec.Command("git", "commit", "--allow-empty", "-m", "initial", "-q")
	cmd.Dir = mainDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}

	cmd = exec.Command("git", "worktree", "add", worktreeDir, "-b", "worktree-branch")
	cmd.Dir = mainDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}

	origDir, _ := os.Getwd()
	os.Chdir(worktreeDir)
	defer os.Chdir(origDir)

	hooksDir, err := hooks.ResolveHooksDir(worktreeDir)
	if err != nil {
		t.Fatalf("ResolveHooksDir: %v", err)
	}

	installer := hooks.NewInstaller(worktreeDir, hooksDir)
	repoCfg := config.HooksConfig{PreCommit: true}
	installed, err := installer.InstallEnabled(repoCfg)
	if err != nil {
		t.Fatalf("InstallEnabled: %v", err)
	}
	if len(installed) != 1 {
		t.Fatalf("expected 1 hook installed, got %d", len(installed))
	}

	mainHooksDir := filepath.Join(mainDir, ".git", "hooks")
	hookPath := filepath.Join(mainHooksDir, "pre-commit")
	if _, err := os.Stat(hookPath); os.IsNotExist(err) {
		t.Fatalf("expected pre-commit hook in main repo's .git/hooks/ (%s), not found", hookPath)
	}

	postCommitPath := filepath.Join(hooksDir, "post-commit")
	if err := os.WriteFile(postCommitPath, []byte(buildPostCommitHookScript("/usr/local/bin/torec")), 0o755); err != nil {
		t.Fatalf("write post-commit: %v", err)
	}
	mainPostCommit := filepath.Join(mainHooksDir, "post-commit")
	if _, err := os.Stat(mainPostCommit); os.IsNotExist(err) {
		t.Fatalf("expected post-commit hook in main repo's .git/hooks/ (%s), not found", mainPostCommit)
	}
}

// ── 11. Schema-refactor specific tests ─────────────────────────────────────────

// TestRecallNextDeliveryOmitsCorrectnessKey validates the delivery leak fix:
// the GET /recall/next response MUST NOT contain the correctness key
// (correct_index) — it is withheld until the user submits. A client that
// inspects delivery JSON must not learn the answer.
func TestRecallNextDeliveryOmitsCorrectnessKey(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	if err := store.SaveQuestion(ctx, "/repo/test", "main", "delivery-leak test",
		[]cache.Choice{
			{Text: "wrong-a", IsCorrect: false, Position: 0},
			{Text: "right", IsCorrect: true, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)

	if strings.Contains(string(body), "correct_index") {
		t.Fatalf("delivery response must not contain correct_index: %s", body)
	}
	if strings.Contains(string(body), "correct_answer") {
		t.Fatalf("delivery response must not contain correct_answer: %s", body)
	}
	_ = ctx
}

// TestSubmitSelectionAndSkipAtomicity exercises the terminal-state guards on
// SubmitSelection and SkipQuestion. Once a question is in a terminal state
// (answered or skipped), subsequent submits and skips must be rejected — no
// rows are written, the status is unchanged.
func TestSubmitSelectionAndSkipAtomicity(t *testing.T) {
	s := setupCache(t)
	ctx := context.Background()

	if err := s.SaveQuestion(ctx, "/repo/test", "main", "atomicity test",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	q, err := s.NextQuestion(ctx, "/repo/test", "main", "test")
	if err != nil || q == nil {
		t.Fatalf("NextQuestion failed: %v", err)
	}

	if err := s.SubmitSelection(ctx, q.ID, []int64{q.Choices[0].ID}, ""); err != nil {
		t.Fatalf("first submit: %v", err)
	}

	if err := s.SubmitSelection(ctx, q.ID, []int64{q.Choices[1].ID}, ""); err == nil {
		t.Fatal("expected second submit to be rejected, got nil error")
	}

	if err := s.SkipQuestion(ctx, q.ID); err == nil {
		t.Fatal("expected skip on answered question to be rejected, got nil error")
	}

	answered, err := s.RecentAnswered(ctx, "/repo/test", "main", 10)
	if err != nil {
		t.Fatalf("RecentAnswered: %v", err)
	}
	if len(answered) != 1 {
		t.Fatalf("expected 1 answered, got %d", len(answered))
	}
	if len(answered[0].Selections) != 1 {
		t.Fatalf("expected 1 selection, got %d", len(answered[0].Selections))
	}
	if answered[0].Selections[0].ChoiceID != q.Choices[0].ID {
		t.Fatal("selection should reference the first (originally chosen) choice, not the late attempt")
	}
}

// TestSkipTerminalGuardSimilarForSkipped verifies the symmetric guard: once
// skipped, a question cannot be answered afterwards.
func TestSkipTerminalGuardSimilarForSkipped(t *testing.T) {
	s := setupCache(t)
	ctx := context.Background()

	if err := s.SaveQuestion(ctx, "/repo/test", "main", "skip-then-answer test",
		[]cache.Choice{
			{Text: "a", IsCorrect: true, Position: 0},
			{Text: "b", IsCorrect: false, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}
	q, err := s.NextQuestion(ctx, "/repo/test", "main", "test")
	if err != nil || q == nil {
		t.Fatalf("NextQuestion failed: %v", err)
	}

	if err := s.SkipQuestion(ctx, q.ID); err != nil {
		t.Fatalf("skip: %v", err)
	}

	if err := s.SubmitSelection(ctx, q.ID, []int64{q.Choices[0].ID}, ""); err == nil {
		t.Fatal("expected submit-after-skip to be rejected, got nil error")
	}

	skipped, err := s.RecentSkipped(ctx, "/repo/test", "main", 10)
	if err != nil {
		t.Fatalf("RecentSkipped: %v", err)
	}
	if len(skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %d", len(skipped))
	}
	if len(skipped[0].Selections) != 0 {
		t.Fatalf("expected zero selections on skipped question, got %d", len(skipped[0].Selections))
	}
}

// ── performance-adaptive-resolver: learner-driven difficulty ─────────────────

// seedAnsweredHistory seeds total answered questions for (repo, branch) with
// `correct` of them answered correctly — the learner history the Performance
// resolver reads at synthesis time. Uses the store API directly (save →
// claim → submit), the same lifecycle the daemon records.
func seedAnsweredHistory(t *testing.T, store *cache.Store, repo, branch string, total, correct int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < total; i++ {
		question := fmt.Sprintf("history question %d", i)
		if err := store.SaveQuestion(ctx, repo, branch, question, buildChoices([]string{"right", "wrong"}, 0), "", nil); err != nil {
			t.Fatalf("seed SaveQuestion %q: %v", question, err)
		}
		claimed, err := store.NextQuestion(ctx, repo, branch, "test")
		if err != nil {
			t.Fatalf("seed NextQuestion: %v", err)
		}
		if claimed == nil {
			t.Fatalf("seeded question %q was not claimable", question)
		}
		answerClaimed(t, store, ctx, claimed, i < correct)
	}
}

// postSynthesisHook fires one pre-commit hook through the pipeline with a
// single-concept extraction (baseline falls through to intermediate) and
// returns once the synthesized question is persisted.
func postSynthesisHook(t *testing.T, provider *scriptedProvider, store *cache.Store, baseURL string) *cache.StoredQuestion {
	t.Helper()
	provider.responses = []string{
		`[{"concept":"retry-pattern","slug":"retry_pattern","source":"code","weight":0.9}]`,
		`{"question":"What is a retry pattern?","choices":["Option A","Option B"],"correct_index":0}`,
	}
	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func retry() {}")))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	return waitForUndeliveredQuestion(t, store, "/repo/test")
}

// TestPipelineHighPerformerEscalatesDifficulty verifies the learner tier: a
// ≥92% recent correctness ratio escalates the (intermediate) commit-signal
// baseline to hard in the captured synthesis prompt, and the 'queued' event
// payload carries the resolved difficulty + fired signals.
func TestPipelineHighPerformerEscalatesDifficulty(t *testing.T) {
	provider := &scriptedProvider{}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	seedAnsweredHistory(t, store, "/repo/test", "main", 20, 19) // ratio 0.95
	q := postSynthesisHook(t, provider, store, baseURL)

	if !strings.Contains(provider.lastReq.System, "Difficulty level: hard") {
		t.Fatalf("expected escalated hard directive in the synthesis prompt, got %q", provider.lastReq.System)
	}

	db := openRawDB(t)
	var payload sql.NullString
	if err := db.QueryRowContext(context.Background(),
		`SELECT payload FROM question_events WHERE question_id = ? AND event_type = 'queued'`, q.ID).Scan(&payload); err != nil {
		t.Fatalf("queued payload query: %v", err)
	}
	if !payload.Valid {
		t.Fatal("expected the queued event to carry the resolution payload")
	}
	var decoded struct {
		ResolvedDifficulty string   `json:"resolved_difficulty"`
		Signals            []string `json:"signals"`
	}
	if err := json.Unmarshal([]byte(payload.String), &decoded); err != nil {
		t.Fatalf("payload JSON: %v (payload: %s)", err, payload.String)
	}
	if decoded.ResolvedDifficulty != "hard" {
		t.Fatalf("expected resolved_difficulty hard, got %q", decoded.ResolvedDifficulty)
	}
	found := false
	for _, s := range decoded.Signals {
		if s == "learner-tier" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected learner-tier among fired signals, got %v", decoded.Signals)
	}
}

// TestPipelineStrugglingLearnerDeEscalatesDifficulty verifies a <50% ratio
// eases the baseline one level (intermediate → easy).
func TestPipelineStrugglingLearnerDeEscalatesDifficulty(t *testing.T) {
	provider := &scriptedProvider{}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	seedAnsweredHistory(t, store, "/repo/test", "main", 20, 7) // ratio 0.35
	postSynthesisHook(t, provider, store, baseURL)

	if !strings.Contains(provider.lastReq.System, "Difficulty level: easy") {
		t.Fatalf("expected de-escalated easy directive in the synthesis prompt, got %q", provider.lastReq.System)
	}
}

// TestPipelineFreshInstallResolvesToCommitSignalBaseline verifies the cold
// start: with no answered history the resolution is the commit-signal
// baseline (intermediate fallback) — no learner tier applied.
func TestPipelineFreshInstallResolvesToCommitSignalBaseline(t *testing.T) {
	provider := &scriptedProvider{}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	postSynthesisHook(t, provider, store, baseURL)

	if !strings.Contains(provider.lastReq.System, "Difficulty level: intermediate") {
		t.Fatalf("expected baseline intermediate directive on fresh install, got %q", provider.lastReq.System)
	}
}

// ── bonus offer routes (spaced-repetition-resurfacing, tasks 2.1/2.2/2.4) ────

// startTestDaemonWithUserConfig is startTestDaemon with a config mutation hook,
// for kill-switch and provider variations.
func startTestDaemonWithUserConfig(t *testing.T, mutate func(*config.UserConfig)) (*engine.Server, *cache.Store, string) {
	t.Helper()

	t.Setenv("TR_HOME", t.TempDir())

	store, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	userCfg := config.DefaultUserConfig()
	if mutate != nil {
		mutate(&userCfg)
	}
	cfg := config.Merge(&userCfg, nil)

	srv := engine.New(cfg, nil, store, nil)

	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	baseURL := fmt.Sprintf("http://localhost:%d", port)

	go srv.Serve(ln)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	})

	waitForDaemon(t, baseURL)
	return srv, store, baseURL
}

// seedDueConcept mints a registry identity through a real sighting and inserts
// a resurfacing row due `overdueDays` days in the past, via the raw handle.
func seedDueConcept(t *testing.T, store *cache.Store, slug, prose string, overdueDays int) {
	t.Helper()
	db := openRawDB(t)
	ctx := context.Background()
	if err := store.Save(ctx, "/repo/seed", "main", []cache.Fingerprint{
		{Concept: prose, Slug: slug, Source: "code", Weight: 1.0},
	}); err != nil {
		t.Fatalf("mint registry identity for %q: %v", slug, err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO resurfacing (slug, seeded_at, next_eligible_after, interval_days)
VALUES (?, ?, ?, 7)`,
		slug, time.Now().UTC().AddDate(0, 0, -14), time.Now().UTC().AddDate(0, 0, -overdueDays)); err != nil {
		t.Fatalf("seed resurfacing row for %q: %v", slug, err)
	}
}

// resurfacingRowFromRawDB reads one scheduler row back for integration-level
// assertions (exit reason, counters, next-eligible time).
type resurfacingState struct {
	NextEligible  time.Time
	DeclinedCount int
	ResurfacedCnt int
	ExitReason    sql.NullString
}

func resurfacingRowFromRawDB(t *testing.T, slug string) resurfacingState {
	t.Helper()
	db := openRawDB(t)
	var r resurfacingState
	var nextRaw string
	if err := db.QueryRowContext(context.Background(),
		`SELECT next_eligible_after, declined_count, resurfaced_count, exit_reason FROM resurfacing WHERE slug = ?`, slug).
		Scan(&nextRaw, &r.DeclinedCount, &r.ResurfacedCnt, &r.ExitReason); err != nil {
		t.Fatalf("read resurfacing row %q: %v", slug, err)
	}
	layouts := []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, nextRaw); err == nil {
			r.NextEligible = parsed
			break
		}
	}
	return r
}

// TestRecallBonusDueServesAndDefers verifies the offer contract: the most-
// overdue due concept is served with its registry prose, the serve applies the
// one-day defer and counts the resurface, and the second request finds nothing
// due (the row comes due again one day after serve) → 204.
func TestRecallBonusDueServesAndDefers(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	seedDueConcept(t, store, "bonus_due", "bonus concept prose", 2)

	resp := mustGET(t, baseURL, "/recall/bonus")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with a due concept, got %d", resp.StatusCode)
	}
	var offer struct {
		Slug  string `json:"slug"`
		Prose string `json:"prose"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&offer); err != nil {
		t.Fatalf("decode offer: %v", err)
	}
	if offer.Slug != "bonus_due" || offer.Prose != "bonus concept prose" {
		t.Fatalf("unexpected offer payload: %+v", offer)
	}

	// Serve-time defer: one day out, resurfaced once.
	row := resurfacingRowFromRawDB(t, "bonus_due")
	if due := time.Until(row.NextEligible); due < 22*time.Hour || due > 26*time.Hour {
		t.Fatalf("expected next_eligible ~1 day out after serve, got %v", due)
	}
	if row.ResurfacedCnt != 1 {
		t.Fatalf("expected resurfaced_count 1, got %d", row.ResurfacedCnt)
	}

	// Already deferred: nothing due → 204.
	r2 := mustGET(t, baseURL, "/recall/bonus")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on the second request (already deferred), got %d", r2.StatusCode)
	}
}

// TestRecallBonusNoneDue returns 204 when no scheduler row exists.
func TestRecallBonusNoneDue(t *testing.T) {
	_, _, baseURL := startTestDaemon(t)
	resp := mustGET(t, baseURL, "/recall/bonus")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 with an empty pool, got %d", resp.StatusCode)
	}
}

// TestRecallBonusDisabled verifies the kill-switch: no offer is ever served
// and the accept route answers 204 as well.
func TestRecallBonusDisabled(t *testing.T) {
	_, store, baseURL := startTestDaemonWithUserConfig(t, func(u *config.UserConfig) {
		u.Recall.Resurfacing = boolPtr(false)
	})
	seedDueConcept(t, store, "disabled_due", "prose", 5)

	resp := mustGET(t, baseURL, "/recall/bonus")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 with resurfacing disabled, got %d", resp.StatusCode)
	}

	accept := mustPOST(t, baseURL, "/recall/bonus/accept",
		[]byte(`{"slug":"disabled_due","repo":"/repo/test","branch":"main"}`))
	defer accept.Body.Close()
	if accept.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 accept with resurfacing disabled, got %d", accept.StatusCode)
	}
}

// TestRecallBonusDeclineRecordsAndExits verifies decline recording on the same
// route family: count increments, the third decline exits declined-out, and an
// unknown slug is a 404.
func TestRecallBonusDeclineRecordsAndExits(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	seedDueConcept(t, store, "declining_due", "prose", 1)

	for i := 1; i <= 2; i++ {
		resp := mustPOST(t, baseURL, "/recall/bonus/decline", []byte(`{"slug":"declining_due"}`))
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("decline %d: expected 200, got %d", i, resp.StatusCode)
		}
		var body struct {
			OK     bool `json:"ok"`
			Exited bool `json:"exited"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decline %d decode: %v", i, err)
		}
		if !body.OK || body.Exited {
			t.Fatalf("decline %d: expected ok=true exited=false, got %+v", i, body)
		}
		row := resurfacingRowFromRawDB(t, "declining_due")
		if row.DeclinedCount != i {
			t.Fatalf("decline %d: expected count %d, got %d", i, i, row.DeclinedCount)
		}
		if row.ExitReason.Valid {
			t.Fatalf("decline %d must not exit, got %q", i, row.ExitReason.String)
		}
	}

	third := mustPOST(t, baseURL, "/recall/bonus/decline", []byte(`{"slug":"declining_due"}`))
	defer third.Body.Close()
	var body struct {
		OK     bool `json:"ok"`
		Exited bool `json:"exited"`
	}
	if err := json.NewDecoder(third.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Exited {
		t.Fatal("expected the third decline to exit the concept")
	}
	row := resurfacingRowFromRawDB(t, "declining_due")
	if row.ExitReason.String != "declined-out" {
		t.Fatalf("expected declined-out, got %q", row.ExitReason.String)
	}

	// Exited: no further offers.
	after := mustGET(t, baseURL, "/recall/bonus")
	defer after.Body.Close()
	if after.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 after declined-out, got %d", after.StatusCode)
	}

	unknown := mustPOST(t, baseURL, "/recall/bonus/decline", []byte(`{"slug":"never_minted"}`))
	defer unknown.Body.Close()
	if unknown.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown slug, got %d", unknown.StatusCode)
	}
}

// TestRecallBonusAcceptSynthesizesAndDelivers verifies the accept flow end to
// end: synthesis at the session's level, storage as a normal row already
// delivered to the shell (no second dequeue — an unrelated queued question is
// untouched), the origin marker in the queued payload, due-concept-only
// provenance, and the answered-out exit once the bonus is resolved.
func TestRecallBonusAcceptSynthesizesAndDelivers(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`{"question":"Why does a circuit breaker trip?","choices":["Because it is right","Because it is wrong"]}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})
	seedDueConcept(t, store, "bonus_due", "bonus concept prose", 3)

	// An unrelated queued question proves the accept path performs no dequeue.
	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "unrelated commit question",
		buildChoices([]string{"a", "b"}, 0), "", nil); err != nil {
		t.Fatalf("seed unrelated: %v", err)
	}

	serve := mustGET(t, baseURL, "/recall/bonus")
	defer serve.Body.Close()
	if serve.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 serve, got %d", serve.StatusCode)
	}

	accept := mustPOST(t, baseURL, "/recall/bonus/accept",
		[]byte(`{"slug":"bonus_due","repo":"/repo/test","branch":"main"}`))
	defer accept.Body.Close()
	if accept.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 accept, got %d", accept.StatusCode)
	}
	var q struct {
		ID           int64    `json:"id"`
		QuestionType string   `json:"question_type"`
		Question     string   `json:"question"`
		Choices      []string `json:"choices"`
	}
	if err := json.NewDecoder(accept.Body).Decode(&q); err != nil {
		t.Fatalf("decode accept: %v", err)
	}
	if q.ID == 0 || q.QuestionType != "multiple_choice" || len(q.Choices) != 2 {
		t.Fatalf("unexpected accept payload: %+v", q)
	}

	// The delivered row: status delivered, claimed by the shell, queued event
	// carries the resurfaced origin and the session's resolved level, and
	// provenance is the due concept only.
	db := openRawDB(t)
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM questions WHERE id = ?`, q.ID).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "delivered" {
		t.Fatalf("expected the bonus question already delivered, got %q", status)
	}
	var actor string
	if err := db.QueryRowContext(ctx,
		`SELECT actor FROM question_events WHERE question_id = ? AND event_type = 'delivered'`, q.ID).Scan(&actor); err != nil {
		t.Fatalf("read delivered event: %v", err)
	}
	if actor != "shell" {
		t.Fatalf("expected delivered event actor shell, got %q", actor)
	}
	var payload sql.NullString
	if err := db.QueryRowContext(ctx,
		`SELECT payload FROM question_events WHERE question_id = ? AND event_type = 'queued'`, q.ID).Scan(&payload); err != nil {
		t.Fatalf("read queued payload: %v", err)
	}
	var decoded struct {
		ResolvedDifficulty string   `json:"resolved_difficulty"`
		Origin             string   `json:"origin"`
		Signals            []string `json:"signals"`
	}
	if err := json.Unmarshal([]byte(payload.String), &decoded); err != nil {
		t.Fatalf("payload JSON: %v", err)
	}
	if decoded.Origin != "resurfaced" {
		t.Fatalf("expected origin resurfaced in the queued payload, got %+v", decoded)
	}
	if decoded.ResolvedDifficulty != "intermediate" {
		t.Fatalf("expected the session's resolved level (intermediate with no history), got %q", decoded.ResolvedDifficulty)
	}
	var provSlugs []string
	rows, err := db.QueryContext(ctx, `SELECT slug FROM question_concepts WHERE question_id = ?`, q.ID)
	if err != nil {
		t.Fatalf("provenance query: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			t.Fatalf("scan: %v", err)
		}
		provSlugs = append(provSlugs, slug)
	}
	if len(provSlugs) != 1 || provSlugs[0] != "bonus_due" {
		t.Fatalf("expected provenance for the due concept only, got %v", provSlugs)
	}

	// No second dequeue: the unrelated question is still queued and untouched.
	depth, err := store.QueueDepth(ctx, "/repo/test", "main")
	if err != nil {
		t.Fatalf("QueueDepth: %v", err)
	}
	if depth != 1 {
		t.Fatalf("expected the unrelated question still queued (depth 1), got %d", depth)
	}

	// Resolving the bonus question exits the concept answered-out.
	body := fmt.Sprintf(`{"id":%d,"selected_index":1}`, q.ID) // an incorrect answer still exits
	answer := mustPOST(t, baseURL, "/recall/select", []byte(body))
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on the bonus answer, got %d", answer.StatusCode)
	}
	row := resurfacingRowFromRawDB(t, "bonus_due")
	if row.ExitReason.String != "answered-out" {
		t.Fatalf("expected answered-out after the bonus resolution, got %q", row.ExitReason.String)
	}
}

// TestRecallBonusAcceptSynthesisFailure verifies the failure path: a 204 with
// no decline and no exit — the serve-time defer stands for the concept.
func TestRecallBonusAcceptSynthesisFailure(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`this is not the JSON contract at all`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})
	seedDueConcept(t, store, "flaky_due", "prose", 3)

	serve := mustGET(t, baseURL, "/recall/bonus")
	defer serve.Body.Close()
	if serve.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 serve, got %d", serve.StatusCode)
	}

	accept := mustPOST(t, baseURL, "/recall/bonus/accept",
		[]byte(`{"slug":"flaky_due","repo":"/repo/test","branch":"main"}`))
	defer accept.Body.Close()
	if accept.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on synthesis failure, got %d", accept.StatusCode)
	}

	// No decline, no exit, and the defer from serve stands (not due again).
	row := resurfacingRowFromRawDB(t, "flaky_due")
	if row.ExitReason.Valid {
		t.Fatalf("expected the concept to stay in the loop, got exit_reason %q", row.ExitReason.String)
	}
	if row.DeclinedCount != 0 {
		t.Fatalf("expected no decline recorded, got %d", row.DeclinedCount)
	}
	if time.Until(row.NextEligible) < 22*time.Hour {
		t.Fatalf("expected the serve-time defer to stand, got next_eligible %v", row.NextEligible)
	}

	// And nothing due yet: a probe returns 204.
	probe := mustGET(t, baseURL, "/recall/bonus")
	defer probe.Body.Close()
	if probe.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 while deferred, got %d", probe.StatusCode)
	}
}

// TestRecallBonusAcceptKilledBeforeResolve pins the kill-after-accept
// scenario: the accept stores the bonus question delivered but unresolved,
// then the session dies before it resolves. The Bonus Question never
// resolved, so the concept must stay in the loop — no decline, no exit, the
// serve-time defer stands, a re-probe finds nothing due, and the orphaned
// delivered row never leaks into a later session's recall_next.
func TestRecallBonusAcceptKilledBeforeResolve(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`{"question":"Why does a circuit breaker trip?","choices":["Because it is right","Because it is wrong"]}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})
	seedDueConcept(t, store, "bonus_due", "bonus concept prose", 3)

	// An unrelated queued question proves the orphaned bonus row is not
	// re-served: recall_next serves queued rows only.
	ctx := context.Background()
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "unrelated commit question",
		buildChoices([]string{"a", "b"}, 0), "", nil); err != nil {
		t.Fatalf("seed unrelated: %v", err)
	}

	serveStart := time.Now().UTC()
	serve := mustGET(t, baseURL, "/recall/bonus")
	defer serve.Body.Close()
	if serve.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 serve, got %d", serve.StatusCode)
	}

	accept := mustPOST(t, baseURL, "/recall/bonus/accept",
		[]byte(`{"slug":"bonus_due","repo":"/repo/test","branch":"main"}`))
	defer accept.Body.Close()
	if accept.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 accept, got %d", accept.StatusCode)
	}
	var q struct {
		ID       int64  `json:"id"`
		Question string `json:"question"`
	}
	if err := json.NewDecoder(accept.Body).Decode(&q); err != nil {
		t.Fatalf("decode accept: %v", err)
	}

	// The session dies here: no select, no skip, no decline.
	row := resurfacingRowFromRawDB(t, "bonus_due")
	if row.ExitReason.Valid {
		t.Fatalf("expected no exit (the Bonus Question never resolved), got %q", row.ExitReason.String)
	}
	if row.DeclinedCount != 0 {
		t.Fatalf("expected no decline recorded, got %d", row.DeclinedCount)
	}
	if elapsed := row.NextEligible.Sub(serveStart); elapsed < 23*time.Hour || elapsed > 25*time.Hour {
		t.Fatalf("expected next_eligible ~serve time + 1 day, got %v after serve", elapsed)
	}
	if row.ResurfacedCnt != 1 {
		t.Fatalf("expected resurfaced_count 1, got %d", row.ResurfacedCnt)
	}
	var status string
	if err := openRawDB(t).QueryRowContext(ctx,
		`SELECT status FROM questions WHERE id = ?`, q.ID).Scan(&status); err != nil {
		t.Fatalf("read bonus status: %v", err)
	}
	if status != "delivered" {
		t.Fatalf("expected the orphaned bonus question delivered and unresolved, got %q", status)
	}

	// Re-probe while deferred: nothing due → 204.
	reprobe := mustGET(t, baseURL, "/recall/bonus")
	defer reprobe.Body.Close()
	if reprobe.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 re-probe while deferred, got %d", reprobe.StatusCode)
	}

	// And the orphaned delivered row never leaks into a later session.
	next := mustGET(t, baseURL, "/recall/next?repo=%2Frepo%2Ftest&branch=main")
	defer next.Body.Close()
	if next.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 next with a queued question, got %d", next.StatusCode)
	}
	var nq struct {
		ID       int64  `json:"id"`
		Question string `json:"question"`
	}
	if err := json.NewDecoder(next.Body).Decode(&nq); err != nil {
		t.Fatalf("decode next: %v", err)
	}
	if nq.ID == q.ID {
		t.Fatalf("the orphaned bonus question leaked into recall_next: %+v", nq)
	}
	if nq.Question != "unrelated commit question" {
		t.Fatalf("expected the unrelated queued question, got %q", nq.Question)
	}
}

// TestMCPContractUnchangedWithDueConcept verifies the MCP surface is untouched
// with resurfacing enabled and a concept due: recall_next / recall_select keep
// their exact response key sets and resources keep their shapes — no bonus
// offer, no Bonus Question, no new fields.
func TestMCPContractUnchangedWithDueConcept(t *testing.T) {
	_, store, baseURL := startTestDaemon(t)
	ctx := context.Background()

	seedDueConcept(t, store, "due_but_mcp_ignored", "prose", 3)
	if err := store.SaveQuestion(ctx, "/repo/test", "main", "mcp contract question",
		[]cache.Choice{
			{Text: "a", IsCorrect: false, Position: 0},
			{Text: "b", IsCorrect: true, Position: 1},
		}, "", nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	session := mcpSession(t, baseURL)

	nextResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_next",
		Arguments: map[string]any{"repo": "/repo/test", "branch": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool recall_next: %v", err)
	}
	var next map[string]any
	if err := json.Unmarshal([]byte(toolText(t, nextResult)), &next); err != nil {
		t.Fatalf("parse: %v", err)
	}
	assertExactKeys(t, "recall_next", next, "id", "question_type", "question", "choices")
	if next["question"] != "mcp contract question" {
		t.Fatalf("expected the Commit Question, got %v", next["question"])
	}
	id := int64(next["id"].(float64))

	selectResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall_select",
		Arguments: map[string]any{"id": id, "selected_index": 1, "skip": false},
	})
	if err != nil {
		t.Fatalf("CallTool recall_select: %v", err)
	}
	var sel map[string]any
	if err := json.Unmarshal([]byte(toolText(t, selectResult)), &sel); err != nil {
		t.Fatalf("parse: %v", err)
	}
	assertExactKeys(t, "recall_select", sel, "ok", "correct", "correct_index", "correct_answer", "feedback")

	// recall://queue keeps its shape — depth and next preview, no bonus fields.
	rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "recall://queue?repo=" + url.QueryEscape("/repo/test") + "&branch=main"})
	if err != nil {
		t.Fatalf("ReadResource queue: %v", err)
	}
	var queue map[string]any
	if err := json.Unmarshal([]byte(rr.Contents[0].Text), &queue); err != nil {
		t.Fatalf("parse queue: %v", err)
	}
	assertExactKeys(t, "recall://queue", queue, "depth", "next")

	// recall://recent keeps its row shape after the MCP answer.
	rrRecent, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "recall://recent?repo=" + url.QueryEscape("/repo/test") + "&branch=main"})
	if err != nil {
		t.Fatalf("ReadResource recent: %v", err)
	}
	var recent []map[string]any
	if err := json.Unmarshal([]byte(rrRecent.Contents[0].Text), &recent); err != nil {
		t.Fatalf("parse recent: %v", err)
	}
	if len(recent) != 1 {
		t.Fatalf("expected 1 recent row, got %d", len(recent))
	}
	assertExactKeys(t, "recall://recent", recent[0],
		"id", "question_type", "status", "question", "choices", "correct_index", "selected_indices", "feedback")

	// And the HTTP recall_next contract stays equally unchanged.
	resp := mustGET(t, baseURL, "/recall/next?repo=/repo/empty&branch=main")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 from an empty queue, got %d", resp.StatusCode)
	}
}

// assertExactKeys fails when m's key set differs from the wanted names — the
// strictness the MCP-frozen-contract check needs.
func assertExactKeys(t *testing.T, what string, m map[string]any, want ...string) {
	t.Helper()
	if len(m) != len(want) {
		t.Fatalf("%s: expected exactly keys %v, got %v", what, want, m)
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			t.Fatalf("%s: expected key %q, got %v", what, k, m)
		}
	}
}

// ── resurfacing headless e2e (task 5.1) ──────────────────────────────────────

// makeConceptDue fast-forwards the store clock: the seeded scheduler row
// becomes overdue `days` days ago.
func makeConceptDue(t *testing.T, slug string, days int) {
	t.Helper()
	db := openRawDB(t)
	if _, err := db.ExecContext(context.Background(),
		`UPDATE resurfacing SET next_eligible_after = ? WHERE slug = ?`,
		time.Now().UTC().AddDate(0, 0, -days), slug); err != nil {
		t.Fatalf("fast-forward %q: %v", slug, err)
	}
}

// TestResurfacingHeadlessLoop drives the retention loop end to end over the
// daemon HTTP contract: hook → question → correct answer seeds the scheduler →
// probe finds nothing due → clock fast-forward → offer served (defer applied)
// → accept synthesizes a fresh marked question → answer → answered-out. Store
// state is asserted at every step.
func TestResurfacingHeadlessLoop(t *testing.T) {
	provider := &scriptedProvider{}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})
	ctx := context.Background()

	// The full AI-call sequence for this run: concept extraction, commit
	// question synthesis, then the bonus synthesis on accept.
	provider.responses = []string{
		`[{"concept":"circuit breaker","slug":"circuit_breaker","source":"code","weight":0.9}]`,
		`{"question":"Why does a circuit breaker trip?","choices":["Right","Wrong"]}`,
		`{"question":"Why would a circuit breaker fail open?","choices":["Right","Wrong"]}`,
	}

	// 1. Commit event: the hook pipeline extracts one concept and queues the
	// commit question.
	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func guard() {}")))
	resp.Body.Close()
	commitQ := waitForUndeliveredQuestion(t, store, "/repo/test")

	// 2. The user records a Hit on the Commit Question.
	claim := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	var claimed struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(claim.Body).Decode(&claimed)
	claim.Body.Close()
	if claimed.ID != commitQ.ID {
		t.Fatalf("expected the commit question claimed, got %d want %d", claimed.ID, commitQ.ID)
	}
	// The delivery withholds the correctness key; the test reads it from the
	// store (the engine shuffles choice order at synthesis time).
	storedQ, err := store.GetQuestion(ctx, claimed.ID)
	if err != nil || storedQ == nil {
		t.Fatalf("GetQuestion: q=%+v err=%v", storedQ, err)
	}
	answer := mustPOST(t, baseURL, "/recall/select?repo=/repo/test&branch=main",
		[]byte(fmt.Sprintf(`{"id":%d,"selected_index":%d}`, claimed.ID, storedQ.CorrectIndex)))
	answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on the commit answer, got %d", answer.StatusCode)
	}

	// 3. Answer-time seeding: the concept is eligible, due in a week (the
	// adaptive baseline resolved intermediate on a cold install).
	row := resurfacingRowFromRawDB(t, "circuit_breaker")
	if row.ExitReason.Valid {
		t.Fatalf("expected a live row after the correct answer, got %q", row.ExitReason.String)
	}
	if due := time.Until(row.NextEligible); due < 6*24*time.Hour || due > 8*24*time.Hour {
		t.Fatalf("expected next_eligible ~7d out, got %v", due)
	}
	// 4. Not due yet: the ask-session probe reports no offer.
	probe := mustGET(t, baseURL, "/recall/bonus")
	probe.Body.Close()
	if probe.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 before the Retention Interval elapses, got %d", probe.StatusCode)
	}

	// 5. Fast-forward the store clock: the concept is now due.
	makeConceptDue(t, "circuit_breaker", 1)
	offer := mustGET(t, baseURL, "/recall/bonus")
	defer offer.Body.Close()
	if offer.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 offer, got %d", offer.StatusCode)
	}
	var served struct {
		Slug  string `json:"slug"`
		Prose string `json:"prose"`
	}
	if err := json.NewDecoder(offer.Body).Decode(&served); err != nil {
		t.Fatalf("decode offer: %v", err)
	}
	if served.Slug != "circuit_breaker" {
		t.Fatalf("unexpected offer: %+v", served)
	}
	// The serve-time defer fired.
	if due := time.Until(resurfacingRowFromRawDB(t, "circuit_breaker").NextEligible); due < 22*time.Hour {
		t.Fatalf("expected the serve-time defer, got %v", due)
	}

	// 6. Accept: a fresh Bonus Question is synthesized (third AI call in
	// the sequence), already delivered to this session.
	accept := mustPOST(t, baseURL, "/recall/bonus/accept",
		[]byte(`{"slug":"circuit_breaker","repo":"/repo/test","branch":"main"}`))
	defer accept.Body.Close()
	if accept.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 accept, got %d", accept.StatusCode)
	}
	var bonus struct {
		ID       int64    `json:"id"`
		Question string   `json:"question"`
		Choices  []string `json:"choices"`
	}
	if err := json.NewDecoder(accept.Body).Decode(&bonus); err != nil {
		t.Fatalf("decode accept: %v", err)
	}
	if bonus.Question != "Why would a circuit breaker fail open?" {
		t.Fatalf("unexpected bonus question: %+v", bonus)
	}

	// 7. The bonus question carries its resurfaced provenance.
	db := openRawDB(t)
	var payload sql.NullString
	if err := db.QueryRowContext(ctx,
		`SELECT payload FROM question_events WHERE question_id = ? AND event_type = 'queued'`, bonus.ID).Scan(&payload); err != nil {
		t.Fatalf("read queued payload: %v", err)
	}
	var decoded struct {
		Origin string `json:"origin"`
	}
	json.Unmarshal([]byte(payload.String), &decoded)
	if decoded.Origin != "resurfaced" {
		t.Fatalf("expected origin resurfaced on the bonus question, got %q", decoded.Origin)
	}

	// 8. Resolving the bonus exits the concept answered-out (max once).
	bonusAnswer := mustPOST(t, baseURL, "/recall/select?repo=/repo/test&branch=main",
		[]byte(fmt.Sprintf(`{"id":%d,"selected_index":0}`, bonus.ID)))
	defer bonusAnswer.Body.Close()
	if bonusAnswer.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on the bonus answer, got %d", bonusAnswer.StatusCode)
	}
	row = resurfacingRowFromRawDB(t, "circuit_breaker")
	if row.ExitReason.String != "answered-out" {
		t.Fatalf("expected answered-out after the bonus resolution, got %q", row.ExitReason.String)
	}

	// 9. Nothing more is ever offered.
	final := mustGET(t, baseURL, "/recall/bonus")
	defer final.Body.Close()
	if final.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 after answered-out, got %d", final.StatusCode)
	}
}

// TestResurfacingHeadlessDeclineLoop drives the decline path end to end:
// correct answer seeds, the clock fast-forward offers, three declines exit
// declined-out and the concept is never offered again.
func TestResurfacingHeadlessDeclineLoop(t *testing.T) {
	provider := &scriptedProvider{responses: []string{
		`[{"concept":"retry backoff","slug":"retry_backoff","source":"code","weight":0.9}]`,
		`{"question":"Why does jitter help backoff?","choices":["Right","Wrong"]}`,
	}}
	_, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func backoff() {}")))
	resp.Body.Close()
	commitQ := waitForUndeliveredQuestion(t, store, "/repo/test")

	claim := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	var claimed struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(claim.Body).Decode(&claimed)
	claim.Body.Close()
	if claimed.ID != commitQ.ID {
		t.Fatalf("expected the commit question claimed, got %d", claimed.ID)
	}
	// The correctness key is withheld at delivery; the test reads the
	// shuffled correct index from the store.
	storedQ, err := store.GetQuestion(context.Background(), claimed.ID)
	if err != nil || storedQ == nil {
		t.Fatalf("GetQuestion: q=%+v err=%v", storedQ, err)
	}
	answer := mustPOST(t, baseURL, "/recall/select?repo=/repo/test&branch=main",
		[]byte(fmt.Sprintf(`{"id":%d,"selected_index":%d}`, claimed.ID, storedQ.CorrectIndex)))
	answer.Body.Close()

	// Not due; fast-forward; offered. Each decline restates the one-day
	// defer, so the clock is fast-forwarded again before the next offer.
	probe := mustGET(t, baseURL, "/recall/bonus")
	probe.Body.Close()
	if probe.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 before due, got %d", probe.StatusCode)
	}
	makeConceptDue(t, "retry_backoff", 1)
	for i := 1; i <= 3; i++ {
		if i > 1 {
			makeConceptDue(t, "retry_backoff", 1)
		}
		offer := mustGET(t, baseURL, "/recall/bonus")
		defer offer.Body.Close()
		if offer.StatusCode != http.StatusOK {
			t.Fatalf("offer %d: expected 200, got %d", i, offer.StatusCode)
		}
		var served struct {
			Slug string `json:"slug"`
		}
		if err := json.NewDecoder(offer.Body).Decode(&served); err != nil {
			t.Fatalf("offer %d decode: %v", i, err)
		}
		if served.Slug != "retry_backoff" {
			t.Fatalf("offer %d: unexpected concept %q", i, served.Slug)
		}

		decline := mustPOST(t, baseURL, "/recall/bonus/decline", []byte(`{"slug":"retry_backoff"}`))
		defer decline.Body.Close()
		var body struct {
			OK     bool `json:"ok"`
			Exited bool `json:"exited"`
		}
		if err := json.NewDecoder(decline.Body).Decode(&body); err != nil {
			t.Fatalf("decline %d decode: %v", i, err)
		}
		if !body.OK || body.Exited != (i == 3) {
			t.Fatalf("decline %d: unexpected response %+v", i, body)
		}
	}

	row := resurfacingRowFromRawDB(t, "retry_backoff")
	if row.ExitReason.String != "declined-out" {
		t.Fatalf("expected declined-out after three declines, got %q", row.ExitReason.String)
	}
	final := mustGET(t, baseURL, "/recall/bonus")
	defer final.Body.Close()
	if final.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 after declined-out, got %d", final.StatusCode)
	}
}

// ── tr-stats: WAL concurrency + headless e2e ─────────────────────────────────

// TestStatsReadOnlyReaderDuringWriteTransaction is the WAL proof (spec: the
// store's journal mode permits a concurrent reader). A daemon-side writer
// holds a write transaction mid-flight while the CLI's read-only stats
// connection reads — both succeed simultaneously, no lock error. The writer
// rides a second raw read-write handle on the same file: at the SQLite level
// that is exactly the daemon's writer mid-transaction (its pool's single
// connection is already open in WAL mode), just without re-deriving the
// unexported pool handle.
func TestStatsReadOnlyReaderDuringWriteTransaction(t *testing.T) {
	t.Setenv("TR_HOME", t.TempDir())
	ctx := context.Background()

	writer, err := cache.Open()
	if err != nil {
		t.Fatalf("open daemon-side store: %v", err)
	}
	defer writer.Close()

	seedAnswered(t, writer, "/repo/test", "main", "wal concurrency question", true,
		[]cache.ConceptRef{{Slug: "wal_concurrency", Weight: 0.9}}, "", time.Now())

	// Writer mid-transaction: one real write held open, uncommitted.
	wTx, err := openRawDB(t).BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin writer transaction: %v", err)
	}
	defer func() { _ = wTx.Rollback() }()
	if _, err := wTx.ExecContext(ctx,
		`UPDATE questions SET feedback = 'mid-pipeline write'`); err != nil {
		t.Fatalf("writer mid-transaction write: %v", err)
	}

	// The CLI stats path reads concurrently: must succeed with the correct
	// numbers despite the uncommitted writer.
	reader, err := cache.OpenReadOnly()
	if err != nil {
		t.Fatalf("open read-only store: %v", err)
	}
	defer reader.Close()
	snap, err := reader.StatsSnapshot(ctx, time.Now())
	if err != nil {
		t.Fatalf("StatsSnapshot during writer transaction: %v", err)
	}
	if got := snap.Answered.Windows[cache.WindowAllTime]; got.CommitAnswered != 1 || got.CommitHit != 1 {
		t.Fatalf("expected 1/1 answered through the concurrent reader, got %+v", got)
	}

	// The writer still commits after the read.
	if err := wTx.Commit(); err != nil {
		t.Fatalf("writer commit after concurrent read: %v", err)
	}
}

// TestStatsDaemonUpThenDownIdenticalOutput is the 4.1 headless e2e: a commit
// is driven through the daemon pipeline to an answered question, `torec
// stats` runs against the same DB while the daemon is still up and
// mid-pipeline (correct numbers, no lock errors), then the daemon is stopped
// and the identical output renders without it.
func TestStatsDaemonUpThenDownIdenticalOutput(t *testing.T) {
	t.Setenv("NO_COLOR", "1") // pin plain output for byte comparison

	provider := &scriptedProvider{responses: []string{
		`[{"concept":"stats-demo","slug":"stats_demo","source":"code","weight":0.9}]`,
		`{"question":"What does the stats view show?","choices":["Retention loop","Nothing"],"correct_index":0}`,
	}}
	srv, store, baseURL := startTestDaemonWithPipeline(t, provider, func(s *cache.Store) *recall.Engine {
		userCfg := config.DefaultUserConfig()
		return recall.New(provider, s, &userCfg.Recall)
	})

	// Drive a commit through the hook pipeline.
	resp := mustPOST(t, baseURL, "/hooks/pre-commit", []byte(hookBody("/repo/test", "+ func statsDemo() {}")))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	waitForUndeliveredQuestion(t, store, "/repo/test")

	// The daemon stays up (and its pool busy) while the question is
	// delivered and answered through the recall HTTP contract.
	claim := mustGET(t, baseURL, "/recall/next?repo=/repo/test&branch=main")
	var q struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(claim.Body).Decode(&q); err != nil {
		t.Fatalf("decode next: %v", err)
	}
	claim.Body.Close()

	// The synthesis contract shuffles choices before delivery, so the
	// correct index is read from the store (the delivery response withholds
	// the correctness key by design).
	stored, err := store.GetQuestion(context.Background(), q.ID)
	if err != nil {
		t.Fatalf("GetQuestion: %v", err)
	}
	if stored.CorrectIndex < 0 {
		t.Fatalf("expected a correct choice, got CorrectIndex %d", stored.CorrectIndex)
	}
	answer := mustPOST(t, baseURL, "/recall/select",
		[]byte(fmt.Sprintf(`{"id":%d,"selected_index":%d}`, q.ID, stored.CorrectIndex)))
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on answer, got %d", answer.StatusCode)
	}

	// Stats while the daemon is still running.
	withDaemon := new(bytes.Buffer)
	if err := runStats(withDaemon); err != nil {
		t.Fatalf("runStats with daemon up: %v", err)
	}

	out := withDaemon.String()
	for _, want := range []string{"1 day", "Answered", "1/1", "Concepts:", "1 covered"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected stats output (daemon up) to contain %q, got:\n%s", want, out)
		}
	}

	// Stop the daemon, then confirm the identical output without it.
	srv.Shutdown(context.Background())
	_ = store

	withoutDaemon := new(bytes.Buffer)
	if err := runStats(withoutDaemon); err != nil {
		t.Fatalf("runStats with daemon down: %v", err)
	}
	if withoutDaemon.String() != out {
		t.Fatalf("stats output differs after daemon shutdown:\nup:\n%s\ndown:\n%s", out, withoutDaemon.String())
	}
}

// TestStatsLeavesStoreByteIdentical is the 3.2 verification (spec: stats
// leaves the store byte-identical): a seeded memory.db hashed before and
// after a `torec stats` run is unchanged — statistics are pure reads, and
// the read-only connection leaves no -wal/-shm residue either.
func TestStatsLeavesStoreByteIdentical(t *testing.T) {
	t.Setenv("TR_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "1")

	s, err := cache.Open()
	if err != nil {
		t.Fatalf("seed open: %v", err)
	}
	seedAnswered(t, s, "/repo/test", "main", "hash-unchanged question", true,
		[]cache.ConceptRef{{Slug: "hash_unchanged", Weight: 0.9}}, "", time.Now())
	if err := s.Close(); err != nil {
		t.Fatalf("seed close (clean close checkpoints the WAL): %v", err)
	}

	dbPath, err := cache.MemoryPath()
	if err != nil {
		t.Fatalf("MemoryPath: %v", err)
	}
	hashAt := func() []byte {
		b, err := os.ReadFile(dbPath)
		if err != nil {
			t.Fatalf("read %s: %v", dbPath, err)
		}
		sum := sha256.Sum256(b)
		return sum[:]
	}
	before := hashAt()

	var buf bytes.Buffer
	if err := runStats(&buf); err != nil {
		t.Fatalf("runStats: %v", err)
	}

	after := hashAt()
	if !bytes.Equal(before, after) {
		t.Fatal("expected memory.db byte-identical after torec stats")
	}

	// The read-only connection may leave SQLite's WAL companions behind
	// (any WAL reader recreates them); the -wal must be empty — no
	// un-checkpointed data — and -shm is a transient index. See the
	// design.md risk note on empty WAL companions.
	entries, err := os.ReadDir(filepath.Dir(dbPath))
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "-wal") {
			info, err := e.Info()
			if err != nil {
				t.Fatalf("stat %s: %v", e.Name(), err)
			}
			if info.Size() != 0 {
				t.Fatalf("expected an empty -wal companion (pure read), got %d bytes", info.Size())
			}
		}
	}
}
