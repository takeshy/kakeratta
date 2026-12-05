package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/takeshy/kakeratta/internal/store"
	"github.com/takeshy/kakeratta/internal/timeline"
)

func TestDictationFormattingBeforePersistence(t *testing.T) {
	const raw = "えー明日は10時に行きます"
	const polished = "明日は10時に行きます。"
	const valid = `{"text":"明日は10時に行きます。"}`
	long := strings.Repeat("あ", 10667)
	for _, tc := range []struct {
		name                  string
		enabled, auto         bool
		input, output, finish string
		status                int
		want                  string
		calls                 int
	}{
		{"auto on", true, true, raw, valid, "stop", 200, polished, 1},
		{"auto off", false, true, raw, "", "", 200, raw, 0},
		{"manual on", true, false, raw, "", "", 200, raw, 0},
		{"payment required", true, true, raw, "", "", 402, raw, 1},
		{"empty text", true, true, raw, `{"text":""}`, "stop", 200, raw, 1},
		{"invalid JSON", true, true, raw, `{"text":`, "stop", 200, raw, 1},
		{"token limit", true, true, raw, valid, "length", 200, raw, 1},
		{"long transcript", true, true, long, "", "", 200, long, 0},
	} {
		for _, path := range []string{"/api/post", "/api/reply"} {
			t.Run(tc.name+path, func(t *testing.T) {
				calls := 0
				model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls++
					var request struct {
						Model string `json:"model"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						t.Error(err)
					}
					if request.Model != "light-model" {
						t.Errorf("model = %q", request.Model)
					}
					if tc.status != http.StatusOK {
						http.Error(w, "provider rejected request", tc.status)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": tc.output}, "finish_reason": tc.finish}}})
				}))
				defer model.Close()
				server, s := app(t)
				settings := s.ConfiguredSettings()
				settings.BaseURL, settings.LowModel, settings.Active = model.URL, "light-model", []string{}
				settings.Speech.FormatBeforeSend = tc.enabled
				if err := s.SaveSettings(settings); err != nil {
					t.Fatal(err)
				}
				if err := s.Append(timeline.Entry{ID: "parent", Root: "parent", Kind: timeline.KindPost, Speaker: timeline.User, Text: "parent"}); err != nil {
					t.Fatal(err)
				}
				const id = "local-12345678-1234-1234-1234-123456789abc"
				body, err := json.Marshal(map[string]any{"clientId": id, "clientAt": time.Now().UTC(), "text": tc.input, "replyTo": "parent", "speechAutoSend": tc.auto})
				if err != nil {
					t.Fatal(err)
				}
				// The outbox reuses this request if it missed the first acknowledgement.
				for range 2 {
					response := httptest.NewRecorder()
					server.ServeHTTP(response, httptest.NewRequest("POST", path, bytes.NewReader(body)))
					if response.Code != http.StatusOK {
						t.Fatalf("status = %d: %s", response.Code, response.Body.String())
					}
					var entry timeline.Entry
					if err := json.Unmarshal(response.Body.Bytes(), &entry); err != nil {
						t.Fatal(err)
					}
					if entry.ID != id || entry.Text != tc.want {
						t.Fatalf("unexpected response for %s", entry.ID)
					}
				}
				if calls != tc.calls {
					t.Errorf("model calls = %d, want %d", calls, tc.calls)
				}
				saved, ok := s.Entry(id)
				if !ok || saved.Text != tc.want {
					t.Fatal("saved entry did not contain expected text")
				}
				if path == "/api/reply" && (saved.Root != "parent" || saved.ReplyTo != "parent") {
					t.Fatalf("reply lost its parent: %+v", saved)
				}
			})
		}
	}
}

func TestLegacySpeechSettingsUseBrowser(t *testing.T) {
	_, s := app(t)
	settings := s.ConfiguredSettings()
	settings.Speech.Provider = "live"
	settings.Speech.FormatBeforeSend = true
	if err := s.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if got := s.ConfiguredSettings().Speech; got.Provider != "browser" || !got.FormatBeforeSend {
		t.Fatalf("speech = %+v", got)
	}
	if got := s.Settings().HighModel; got != store.NemotronUltra {
		t.Fatalf("high = %q", got)
	}
}
