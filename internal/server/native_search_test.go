package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/takeshy/kakeratta/internal/store"
	"github.com/takeshy/kakeratta/internal/timeline"
	"github.com/takeshy/kakeratta/internal/tools"
)

func TestNativeSearchFromPersonaToPrivateTimeline(t *testing.T) {
	s, ws := app(t)
	settings := ws.Settings()
	settings.ProviderProfiles = map[string]store.InferenceProfile{
		"openai": {APIKey: "openai-key", MiddleModel: "openai-model", NativeWebSearch: true},
		"gemini": {APIKey: "gemini-key", MiddleModel: "gemini-model", NativeWebSearch: true},
	}
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	var calls int
	http.DefaultTransport = pushTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		if !strings.Contains(body, "JAXA") || strings.Contains(body, "api_key") {
			t.Fatalf("wrong search input %s", body)
		}
		var result string
		switch r.URL.String() {
		case "https://api.openai.com/v1/responses":
			if r.Header.Get("Authorization") != "Bearer openai-key" || !strings.Contains(body, `"effort":"medium"`) || !strings.Contains(body, `"type":"web_search"`) || !strings.Contains(body, `"tool_choice":"required"`) {
				t.Fatal("missing OpenAI search settings")
			}
			result = `{"status":"completed","output":[{"type":"web_search_call","status":"completed"},{"type":"message","content":[{"type":"output_text","text":"verified","annotations":[{"type":"url_citation","title":"space","url":"https://example.com/space"}]}]}]}`
		case "https://generativelanguage.googleapis.com/v1beta/models/gemini-model:generateContent":
			if r.Header.Get("x-goog-api-key") != "gemini-key" || !strings.Contains(body, `"thinkingLevel":"MEDIUM"`) || !strings.Contains(body, `"googleSearch":{}`) {
				t.Fatal("missing Google Search settings")
			}
			result = `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"private grounded answer"}]},"groundingMetadata":{"groundingChunks":[{"web":{"title":"space","uri":"https://example.com/space"}}],"searchEntryPoint":{"renderedContent":"<div>search suggestions</div>"}}}]}`
		default:
			t.Fatalf("unexpected search destination: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	settings.ChatProvider = "openai"
	registry := tools.New(s.tools).WithWorkspaceSearch(settings)
	ctx := context.Background()
	if _, err := registry.For(nil).Run(ctx, "web_search", tools.Args{"query": "JAXA"}, nil); err == nil || calls != 0 {
		t.Fatal("missing persona permission accepted")
	}
	hits, err := registry.For([]string{"web_search"}).Run(ctx, "web_search", tools.Args{"query": "JAXA"}, nil)
	if err != nil || hits.Text != "verified" || len(hits.Sources) != 1 || calls != 1 {
		t.Fatalf("OpenAI results: %+v %v", hits, err)
	}
	settings.ChatProvider = "gemini"
	if err := ws.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	tool := tools.New(s.tools).WithWorkspaceSearch(settings).For([]string{"web_search"})
	if !tool.ReadAvailable("web_search", nil) {
		t.Fatal("native search required Tavily key")
	}
	deferred, err := tool.Run(ctx, "web_search", tools.Args{"query": "JAXA", "topic": "news"}, nil)
	if err != nil || len(deferred.Sources) != 1 || !strings.Contains(deferred.Sources[0].GoogleSearchQuery, "day") || calls != 1 {
		t.Fatalf("deferred query: %+v %v", deferred, err)
	}
	entry := timeline.Entry{ID: "remark", Speaker: "space", Kind: timeline.KindRemark, At: time.Now(), GoogleSearchQueries: []string{deferred.Sources[0].GoogleSearchQuery}}
	if err := ws.Append(entry); err != nil {
		t.Fatal(err)
	}
	load := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "/api/entry/remark/google-search?language=ja", nil))
		return w
	}
	history := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/api/entry/remark/google-search", nil))
		return w
	}
	if got := history(); got.Code != 200 || strings.Contains(got.Body.String(), "text") || calls != 1 {
		t.Fatalf("history lookup triggered a search: %s", got.Body.String())
	}
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- load() }()
	}
	live := 0
	for range 2 {
		w := <-responses
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "private grounded answer") {
			t.Fatalf("private response: %d %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "search suggestions") {
			live++
		}
	}
	if live != 1 || calls != 2 {
		t.Fatalf("parallel opens: %d live answers, %d total provider calls", live, calls)
	}
	if stored, _ := ws.Entry(entry.ID); stored.Text != "" || len(stored.Sources) != 0 {
		t.Fatal("grounded result persisted")
	}
	settings.OpenRouterMode = true
	if err := ws.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	for _, got := range []*httptest.ResponseRecorder{load(), history()} {
		if got.Code != 200 || calls != 2 || strings.TrimSpace(got.Body.String()) != `{"text":"private grounded answer"}` {
			t.Fatalf("reopen after provider switch: calls=%d response=%s", calls, got.Body.String())
		}
	}
	if _, err := ws.DeleteEntry(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	if history().Code != 404 {
		t.Fatal("deleted entry retained private history")
	}
	if _, exists, err := ws.Record(ctx, store.RecordGoogleHistory, entry.ID); exists || err != nil {
		t.Fatal("deleted entry retained its stored text", err)
	}
	if err := ws.SaveGoogleSearchText(ctx, entry.ID, "late"); err != store.ErrEntryMissing {
		t.Fatal("late result revived deleted history", err)
	}
	if tools.New(s.tools).WithWorkspaceSearch(settings).For([]string{"web_search"}).ReadAvailable("web_search", nil) {
		t.Fatal("OpenRouter inherited native search")
	}
}
