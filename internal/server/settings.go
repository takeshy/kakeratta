package server

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/takeshy/kakeratta/internal/avatar"
	"github.com/takeshy/kakeratta/internal/llm"
	"github.com/takeshy/kakeratta/internal/store"
	"github.com/takeshy/kakeratta/internal/tools"
	"github.com/takeshy/kakeratta/internal/websearch"
)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	settings := s.store.ConfiguredSettings()
	// Keys go out to the page only as "set or not". The page never needs them,
	// and a page that does not have them cannot leak them.
	settings.APIKey = masked(settings.APIKey)
	settings.OpenRouterAPIKey = masked(settings.OpenRouterAPIKey)
	for id, profile := range settings.ProviderProfiles {
		profile.APIKey = masked(profile.APIKey)
		settings.ProviderProfiles[id] = profile
	}
	settings.Search.APIKey = masked(settings.Search.APIKey)
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	current := s.store.ConfiguredSettings()
	next := current
	// Track an explicit key separately: omitted and null values reuse the
	// saved key, and cannot authorize sending it to a different endpoint.
	body := struct {
		*store.Settings
		APIKey   *string                    `json:"apiKey"`
		Profiles map[string]json.RawMessage `json:"providerProfiles"`
	}{Settings: &next}
	if err := readJSON(r, &body); err != nil {
		fail(w, http.StatusBadRequest, "設定を読めませんでした")
		return
	}
	if next.ChatProvider != "" && store.DirectEndpoint(next.ChatProvider) == "" {
		fail(w, http.StatusBadRequest, "Unknown AI provider")
		return
	}
	if len(body.Profiles) > 0 {
		next.ProviderProfiles = maps.Clone(current.ProviderProfiles)
		if next.ProviderProfiles == nil {
			next.ProviderProfiles = make(map[string]store.InferenceProfile)
		}
		for id, raw := range body.Profiles {
			profile := current.ProviderProfiles[id]
			if store.DirectEndpoint(id) == "" || json.Unmarshal(raw, &profile) != nil {
				fail(w, http.StatusBadRequest, "Invalid AI provider profile")
				return
			}
			for _, effort := range []string{profile.MiddleEffort, profile.LowEffort} {
				switch effort {
				case "", "default", "low", "medium", "high":
				default:
					fail(w, http.StatusBadRequest, "Invalid reasoning effort")
					return
				}
			}
			profile.APIKey = unmask(strings.TrimSpace(profile.APIKey), current.ProviderProfiles[id].APIKey)
			next.ProviderProfiles[id] = profile
		}
	}
	next.Profile.Name = strings.TrimSpace(next.Profile.Name)
	next.Profile.Icon = strings.TrimSpace(next.Profile.Icon)
	if len([]rune(next.Profile.Name)) > 40 || len([]rune(next.Profile.Icon)) > 4 {
		fail(w, http.StatusBadRequest, "名前は40文字以内、アイコンは絵文字1つにしてください")
		return
	}
	next.DailyTime = strings.TrimSpace(next.DailyTime)
	if !store.ValidDailyTime(next.DailyTime) {
		fail(w, http.StatusBadRequest, "毎日の時刻は 00:00〜23:59 の形で指定してください")
		return
	}
	if err := avatar.Validate(next.Profile.Avatar); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	// Persona schedules and planners have their own endpoints; a stale
	// settings form must not undo them.
	next.DailyCheckIns = current.DailyCheckIns
	next.Planners = current.Planners
	// Once launched from the Home Screen stays so; a form loaded before then
	// must not clear it.
	next.HomeScreenLaunched = next.HomeScreenLaunched || current.HomeScreenLaunched
	// A masked key coming back means "unchanged", not "set it to asterisks".
	if body.APIKey != nil {
		next.APIKey = *body.APIKey
	}
	reusedKey := (body.APIKey == nil || next.APIKey == "********") && current.APIKey != ""
	next.APIKey = unmask(next.APIKey, current.APIKey)
	// A saved key belongs to the endpoint it was entered for. Moving it to
	// another address takes the key typed again, so a changed URL can never
	// carry a key it was not given for.
	if reusedKey && next.Endpoint() != current.Endpoint() {
		fail(w, http.StatusBadRequest, "接続先を変えるときはAPIキーを入力し直してください")
		return
	}
	next.OpenRouterAPIKey = unmask(next.OpenRouterAPIKey, current.OpenRouterAPIKey)
	next.Search.APIKey = unmask(next.Search.APIKey, current.Search.APIKey)
	if err := s.store.SaveSettings(next); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Switching the agent off hands its waiting turns back at once, since it
	// can no longer call in to answer them.
	if next.ExternalAgent.Paused && !current.ExternalAgent.Paused && s.runner != nil {
		s.runner.ResetExternalAgent()
	}
	s.scheduleIndex()
	// The time zone and the check-ins are among the settings.
	s.runner.Rearm()
	s.getSettings(w, r)
}

func (s *Server) getModels(w http.ResponseWriter, r *http.Request) {
	client, settings := s.client()
	if id := r.URL.Query().Get("provider"); id != "" &&
		(settings.ChatProvider != id || settings.OpenRouterMode || store.DirectEndpoint(id) == "" || client.APIKey == "") {
		fail(w, http.StatusBadRequest, "AIの設定を確認してください")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	models, err := client.Models(ctx)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

// checkModel exercises the same required-function contract as persona routing.
func (s *Server) checkModel(w http.ResponseWriter, r *http.Request) {
	client, settings := s.client()
	id := r.PathValue("provider")
	if store.DirectEndpoint(id) == "" || settings.ChatProvider != id || settings.OpenRouterMode ||
		client.APIKey == "" || settings.MiddleModel == "" {
		fail(w, http.StatusBadRequest, "AIの設定を確認してください")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	reply, err := client.Complete(ctx, llm.Request{
		Purpose: "connection_check", UseMiddleEffort: true, Model: settings.MiddleModel,
		Messages: []llm.Message{{Role: "user", Content: "Call confirm to confirm the connection."}},
		Tools:    []llm.Tool{{Name: "confirm", Description: "Confirm the connection."}}, ToolChoice: "required",
	})
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(reply.Calls) == 0 || reply.Calls[0].Name != "confirm" {
		fail(w, http.StatusBadGateway, "モデルがツール呼び出しを返しませんでした")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) getOpenRouterModels(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings()
	if strings.TrimSpace(settings.OpenRouterAPIKey) == "" {
		fail(w, http.StatusBadRequest, "OpenRouter APIキーを入力してください")
		return
	}
	client := llm.NewOpenRouter(store.OpenRouterBaseURL, settings.OpenRouterAPIKey)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	check, err := http.NewRequestWithContext(ctx, http.MethodGet, store.OpenRouterBaseURL+"/key", nil)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	check.Header.Set("Authorization", "Bearer "+settings.OpenRouterAPIKey)
	response, err := client.HTTP.Do(check)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	_ = response.Body.Close()
	if response.StatusCode >= 300 {
		fail(w, http.StatusBadGateway, "OpenRouter APIキーを確認できませんでした")
		return
	}
	models, err := client.Models(ctx)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *Server) checkSearch(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings()
	native := websearch.NativeFor(settings, s.observeUsage)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if native != nil {
		if !native.Enabled() {
			message := "「モデル」で「モデル一覧を取得」を押し、内蔵検索に対応する「標準モデル」を選んでください。"
			if strings.TrimSpace(settings.ProviderProfiles[native.Provider].APIKey) == "" {
				message = "「モデル」でこのプロバイダーの API キーを入力してください。"
			}
			fail(w, http.StatusBadRequest, message)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if native.Provider == "gemini" {
			answer, err := native.GeminiSearch(ctx, "What is the official website for Google Search?", r.URL.Query().Get("language"))
			s.tools.ObserveWebSearch(ctx, err != nil)
			if err != nil {
				fail(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, answer)
			return
		}
		_, err := native.OpenAISearch(ctx, "What is the official website for OpenAI?")
		s.tools.ObserveWebSearch(ctx, err != nil)
		if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
	} else {
		client := websearch.New(settings.Search.APIKey)
		client.Observe = s.tools.ObserveWebSearch
		if _, err := client.Search(ctx, "kakeratta", 1); err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) googleSearchAnswer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	entry, ok := s.store.Entry(r.PathValue("id"))
	if !ok || entry.Deleted || len(entry.GoogleSearchQueries) == 0 {
		fail(w, http.StatusNotFound, "検索が見つかりません")
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodPost {
		held, release, err := s.store.Lock(ctx, "google-search-"+entry.ID)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		defer release()
		ctx = held
	}
	data, exists, err := s.store.Record(ctx, store.RecordGoogleHistory, entry.ID)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if exists {
		writeJSON(w, http.StatusOK, map[string]json.RawMessage{"text": data})
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	native := websearch.NativeFor(s.store.Settings(), s.observeUsage)
	if !native.Enabled() || native.Provider != "gemini" {
		fail(w, http.StatusBadRequest, "設定で Gemini の Google 検索を選んでください")
		return
	}
	ctx = llm.WithTrace(ctx, llm.Trace{Persona: entry.Speaker, Trigger: entry.ReplyTo, Wake: "post"})
	answer, err := native.GeminiSearch(ctx, strings.Join(entry.GoogleSearchQueries, "\n"), r.URL.Query().Get("language"))
	s.tools.ObserveWebSearch(ctx, err != nil)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := s.store.SaveGoogleSearchText(ctx, entry.ID, answer.Text); err != nil {
		if err == store.ErrEntryMissing {
			fail(w, http.StatusNotFound, err.Error())
		} else {
			fail(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) getAbout(w http.ResponseWriter, r *http.Request) {
	about := map[string]any{
		"version": s.version,
		"providers": []map[string]string{
			{"id": string(store.ProviderNebius), "label": "Nebius Token Factory", "endpoint": store.NebiusBaseURL},
			{"id": "openrouter", "label": "OpenRouter", "endpoint": store.OpenRouterBaseURL},
			{"id": "openai", "label": "OpenAI", "endpoint": store.OpenAIBaseURL},
			{"id": "gemini", "label": "Gemini", "endpoint": store.GeminiBaseURL},
		},
		"nemotron": map[string]string{"low": store.NemotronLightning, "middle": store.NemotronSuperVL, "high": store.NemotronSuperVL},
		// What the operator wired up, so the page can say what personas can reach.
		"tools":      tools.New(s.tools).Names(),
		"mcpServers": s.tools.MCP.Servers(),
	}
	// Where the files are is worth saying only on the machine that holds them.
	// A hosted workspace lives in Firestore and object storage, and the
	// directory left behind is a scratch one nobody can open.
	if s.workspaceKey == "" {
		about["workspace"] = s.store.Root()
	}
	writeJSON(w, http.StatusOK, about)
}

func masked(key string) string {
	if strings.TrimSpace(key) == "" {
		return ""
	}
	return "********"
}

func unmask(next, current string) string {
	if next == "********" {
		return current
	}
	return next
}
