package persona

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/takeshy/kakeratta/internal/llm"
	"github.com/takeshy/kakeratta/internal/store"
)

type decisionTransport func(*http.Request) (*http.Response, error)

func (fn decisionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestNativeDecisionsAndRouterOverride(t *testing.T) {
	for _, provider := range []string{"openai", "gemini"} {
		t.Run(provider, func(t *testing.T) {
			key := provider + "-key"
			client := llm.NewDirect(provider, store.DirectEndpoint(provider), key)
			settings := store.Settings{ChatProvider: provider, OpenRouterAPIKey: "unused", APIKey: "unused", ProviderProfiles: map[string]store.InferenceProfile{}}
			subjects := []Skill{{ID: "book", Domain: "reading books"}, {ID: "food", Domain: "a meal"}}
			var record llm.CallRecord
			client.Observe = func(r llm.CallRecord) { record = r }
			const post = "I just ate a meal."
			var requests int
			var invalid bool
			client.HTTP.Transport = decisionTransport(func(r *http.Request) (*http.Response, error) {
				requests++
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				response := ""
				if settings.ProviderProfiles[provider].RouterModel != "" {
					want := store.GeminiBaseURL + "/chat/completions"
					response = `{"choices":[{"message":{"content":"{\"deliver\":[\"food\"]}"}}]}`
					if provider == "openai" {
						want = store.OpenAIBaseURL + "/responses"
						response = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"deliver\":[\"food\"]}"}]}]}`
					}
					if r.URL.String() != want || body["model"] != settings.RouterModel {
						t.Fatalf("incorrect ordinary router: %s, %v", r.URL, body["model"])
					}
				} else {
					input, _ := json.Marshal(body["input"])
					questions, _ := json.Marshal(body["questions"])
					if !strings.Contains(string(input), post) || !strings.Contains(string(questions), "reading books") || !strings.Contains(string(questions), "a meal") || body["state"] != nil {
						t.Fatal("missing shared evidence or independent conditions")
					}
					if provider == "openai" {
						if r.URL.String() != "https://api.openai.com/v1/decisions" || body["model"] != "gpt-6-luna" || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("x-goog-api-key") != "" {
							t.Fatal("incorrect OpenAI request")
						}
						q := body["questions"].([]any)
						first := q[0].(map[string]any)
						if len(q) != 2 || first["name"] != "q0" || first["type"] != "choice" || len(first["choices"].([]any)) != 2 {
							t.Fatal("incorrect choice questions")
						}
						response = `{"answers":[{"type":"choice","name":"q1","choice":"deliver"},{"type":"choice","name":"q0","choice":"exclude"}],"usage":{"input_tokens":12,"output_tokens":0,"total_tokens":12}}`
						if invalid {
							response = `{"answers":[{"type":"choice","name":"q1","choice":"deliver"},{"type":"refusal","name":"q0"}]}`
						}
					} else {
						if r.URL.String() != "https://generativelanguage.googleapis.com/v1beta/decisions" || body["model"] != "gemini-decision-1" || r.Header.Get("x-goog-api-key") != key || r.Header.Get("Authorization") != "" {
							t.Fatal("incorrect Gemini request")
						}
						q := body["questions"].(map[string]any)
						first := q["q0"].(map[string]any)
						if len(q) != 2 || first["type"] != "choice" || len(first["criteria"].(map[string]any)) != 2 || body["input"].([]any)[0].(map[string]any)["type"] != "text" {
							t.Fatal("incorrect choice questions")
						}
						response = `{"answers":{"q1":{"type":"choice","choice":"deliver"},"q0":{"type":"choice","choice":"exclude"}},"usage":{"total_input_tokens":12,"total_output_tokens":0,"total_tokens":12}}`
						if invalid {
							response = `{"answers":{"q1":{"type":"choice","choice":"deliver"}}}`
						}
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
			})
			route := func() Routing {
				return routeConfigured(context.Background(), client, settings, subjects, nil, Entryish{ID: "post1", Text: post})
			}
			got := route()
			if !got.Answered || !reflect.DeepEqual(got.Deliver, []string{"food"}) || !reflect.DeepEqual(got.Excluded, map[string]string{"book": ""}) || requests != 1 {
				t.Fatalf("routing: %+v", got)
			}
			if record.Provider != provider || record.Model != store.DecisionModel(provider) || record.Purpose != "routing" || record.Trigger != "post1" || record.Outcome != "success" || record.Usage == nil || record.Usage.Input == nil || *record.Usage.Input != 12 || record.Usage.Output == nil || *record.Usage.Output != 0 {
				t.Fatalf("usage: %+v", record)
			}
			invalid = true
			got = route()
			if got.Answered || got.Error == "" || len(got.Deliver) > 0 || requests != 2 {
				t.Fatalf("invalid response: %+v", got)
			}
			settings.RouterModel = "normal-router"
			if provider == "openai" {
				settings.RouterModel = "gpt-6-luna"
			}
			settings.ProviderProfiles[provider] = store.InferenceProfile{RouterModel: settings.RouterModel}
			if got = route(); !got.Answered || !reflect.DeepEqual(got.Deliver, []string{"food"}) || requests != 3 {
				t.Fatalf("override: %+v", got)
			}
		})
	}
}
