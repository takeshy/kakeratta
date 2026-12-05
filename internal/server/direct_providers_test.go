package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/takeshy/kakeratta/internal/llm"
	"github.com/takeshy/kakeratta/internal/store"
)

func TestDirectProviderSettingsAndRequests(t *testing.T) {
	s, ws := app(t)
	put := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("PUT", "/api/settings", strings.NewReader(body)))
		if w.Code != 200 || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("settings failed or exposed a key: status %d", w.Code)
		}
	}
	put(`{"apiKey":"private-nebius","providerProfiles":{"openai":{"apiKey":"private-openai","middleModel":"a"},"gemini":{"apiKey":"private-gemini","middleModel":"b"}}}`)
	for _, tc := range []struct{ provider, endpoint, model, router string }{
		{"openai", "https://api.openai.com/v1", "a", "gpt-6-luna"},
		{"gemini", "https://generativelanguage.googleapis.com/v1beta/openai", "b", "gemini-decision-1"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			put(`{"chatProvider":"` + tc.provider + `","providerProfiles":{"` + tc.provider + `":{"apiKey":"********","visionModel":"image"}}}`)
			client, effective := s.client()
			if client.BaseURL != tc.endpoint || client.APIKey != "private-"+tc.provider || effective.MiddleModel != tc.model ||
				effective.HighModel != tc.model || effective.LowModel != tc.model || effective.RouterModel != tc.router || effective.VisionModel != "image" {
				t.Fatal("incorrect endpoint, credentials or model slots")
			}
			original := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = original })
			networkCalls := 0
			http.DefaultTransport = pushTransport(func(r *http.Request) (*http.Response, error) {
				networkCalls++
				if r.Header.Get("Authorization") != "Bearer private-"+tc.provider {
					t.Error("incorrect authorization")
				}
				response := `{"data":[{"id":"` + tc.model + `"}]}`
				switch r.URL.String() {
				case tc.endpoint + "/models":
					if r.Method != "GET" {
						t.Error("expected GET")
					}
				case tc.endpoint + "/responses", tc.endpoint + "/chat/completions":
					if strings.HasSuffix(r.URL.Path, "/responses") != (tc.provider == "openai") {
						t.Error("wrong provider API")
					}
					var body struct {
						Model      string
						ToolChoice string `json:"tool_choice"`
					}
					if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != tc.model || body.ToolChoice != "required" {
						t.Error("incorrect inference request")
					}
					response = `{"choices":[{"message":{"tool_calls":[{"id":"t","function":{"name":"confirm","arguments":"{}"}}]}}]}`
					if tc.provider == "openai" {
						response = `{"status":"completed","output":[{"type":"function_call","name":"confirm","call_id":"t","arguments":"{}"}]}`
					}
				default:
					t.Fatalf("unexpected request to %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
			})
			for _, req := range []*http.Request{httptest.NewRequest("GET", "/api/models?provider="+tc.provider, nil), httptest.NewRequest("POST", "/api/models/check/"+tc.provider, nil)} {
				w := httptest.NewRecorder()
				s.ServeHTTP(w, req)
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", req.URL, w.Code, w.Body.String())
				}
			}
			if networkCalls != 2 {
				t.Fatalf("got %d provider requests", networkCalls)
			}
		})
	}
	put(`{"providerProfiles":{"gemini":{"apiKey":""}}}`)
	c, _ := s.client()
	if _, err := c.Chat(context.Background(), llm.Request{Model: "b"}); err != llm.ErrNotConfigured {
		t.Fatal("missing Gemini key must keep inference unconfigured")
	}
	put(`{"chatProvider":""}`)
	c, _ = s.client()
	if c.APIKey != "private-nebius" || c.BaseURL != store.NebiusBaseURL || ws.Settings().ProviderProfiles["openai"].APIKey != "private-openai" {
		t.Fatal("provider switch lost saved configuration")
	}
}
