package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/takeshy/kakeratta/internal/llm"
	"github.com/takeshy/kakeratta/internal/store"
	"github.com/takeshy/kakeratta/internal/timeline"
)

// Native uses the selected provider's standard model and that profile's key.
type Native struct {
	Provider   string
	model, key string
	effort     string
	observe    func(llm.CallRecord)
}

func NativeFor(settings store.Settings, observe func(llm.CallRecord)) *Native {
	profile := settings.ProviderProfiles[settings.ChatProvider]
	if settings.OpenRouterMode || !profile.NativeWebSearch || store.DirectEndpoint(settings.ChatProvider) == "" {
		return nil
	}
	return &Native{Provider: settings.ChatProvider, model: strings.TrimSpace(profile.MiddleModel), effort: store.SlotEffort(profile.MiddleEffort, "medium"), key: strings.TrimSpace(profile.APIKey), observe: observe}
}

func (n *Native) Enabled() bool { return n != nil && n.key != "" && n.model != "" }

type GroundedAnswer struct {
	Text    string            `json:"text"`
	Sources []timeline.Source `json:"sources"`
}

func (a *GroundedAnswer) addSource(label, link string) {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return
	}
	for _, s := range a.Sources {
		if s.URL == link {
			return
		}
	}
	if label == "" {
		label = u.Hostname()
	}
	a.Sources = append(a.Sources, timeline.Source{Label: label, URL: link})
}

func (o SearchOptions) NativeQuery(query string) string {
	if o.Topic == "news" && o.TimeRange == "" && o.StartDate == "" && o.EndDate == "" {
		o.TimeRange = "day"
	}
	if o == (SearchOptions{}) {
		return query
	}
	filters, _ := json.Marshal(o)
	return fmt.Sprintf("%s\nPublication filters: %s. Check the publication dates in the sources.", query, filters)
}

func (n *Native) OpenAISearch(ctx context.Context, query string) (GroundedAnswer, error) {
	if !n.Enabled() || n.Provider != "openai" {
		return GroundedAnswer{}, ErrNotConfigured
	}
	endpoint := store.OpenAIBaseURL + "/responses"
	body := map[string]any{
		"model": n.model, "store": false, "input": query,
		"instructions": "Search the web for this query. Give concise factual findings in the language of the query with citations to their sources.",
		"tools":        []map[string]string{{"type": "web_search"}}, "tool_choice": "required", "max_tool_calls": 1,
		"include": []string{"web_search_call.action.sources"},
	}
	if n.effort != "" {
		body["reasoning"] = map[string]string{"effort": n.effort}
	}
	var response struct {
		Status string
		Output []struct {
			Type, Status string
			Action       struct{ Sources []struct{ URL, Title string } }
			Content      []struct {
				Type, Text  string
				Annotations []struct{ Type, URL, Title string }
			}
		}
		Usage *struct {
			Input  *int `json:"input_tokens"`
			Output *int `json:"output_tokens"`
			Total  *int `json:"total_tokens"`
		}
	}
	var answer GroundedAnswer
	err := n.request(ctx, endpoint, body, &response, func(rec *llm.CallRecord) error {
		if u := response.Usage; u != nil {
			rec.Usage = &llm.Usage{Input: u.Input, Output: u.Output, Total: u.Total}
		}
		searched := false
		for _, item := range response.Output {
			if item.Type == "web_search_call" && item.Status == "completed" {
				searched = true
			}
			if item.Type != "message" {
				continue
			}
			for _, p := range item.Content {
				if p.Type != "output_text" {
					continue
				}
				answer.Text += p.Text
				for _, a := range p.Annotations {
					if a.Type == "url_citation" {
						answer.addSource(a.Title, a.URL)
					}
				}
			}
		}
		for _, item := range response.Output {
			if item.Type == "web_search_call" {
				for _, s := range item.Action.Sources {
					answer.addSource(s.Title, s.URL)
				}
			}
		}
		if response.Status != "completed" || !searched || answer.Text == "" || len(answer.Sources) == 0 {
			return errors.New("OpenAI Web Search did not return a completed search with sources")
		}
		return nil
	})
	return answer, err
}

func (n *Native) request(ctx context.Context, endpoint string, body, result any, validate func(*llm.CallRecord) error) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if n.Provider == "gemini" {
		req.Header.Set("x-goog-api-key", n.key)
	} else {
		req.Header.Set("Authorization", "Bearer "+n.key)
	}
	if n.observe != nil {
		ctx = llm.WithUsageObserver(ctx, n.observe)
	}
	rec := llm.NewCallRecord(ctx, endpoint, n.model, "web_search", 1, 1)
	defer rec.Log()
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		rec.Outcome = "transport_error"
		return err
	}
	defer res.Body.Close()
	rec.Status = res.StatusCode
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		rec.Outcome = "http_error"
		return fmt.Errorf("%s Web Search (%s): HTTP %d", n.Provider, n.model, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(result); err != nil {
		rec.Outcome = "decode_error"
		return err
	}
	if err := validate(rec); err != nil {
		rec.Outcome = "invalid_response"
		return err
	}
	rec.Outcome = "success"
	return nil
}

// GeminiSearch returns the provider's original answer and search suggestions to
// the private timeline view. Its response is never part of a persona's tool log.
func (n *Native) GeminiSearch(ctx context.Context, query, language string) (GoogleAnswer, error) {
	if !n.Enabled() || n.Provider != "gemini" {
		return GoogleAnswer{}, ErrNotConfigured
	}
	if strings.ContainsAny(n.model, "/?#") {
		return GoogleAnswer{}, errors.New("Invalid Gemini model ID")
	}
	endpoint := "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(n.model) + ":generateContent"
	instruction := "Use Google Search to answer the query concisely with recent, verifiable information. Answer in the language of the query."
	if language == "ja" {
		instruction += " Write the answer in Japanese."
	}
	if language == "en" {
		instruction += " Write the answer in English."
	}
	body := map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": instruction}}},
		"contents":          []map[string]any{{"role": "user", "parts": []map[string]string{{"text": query}}}},
		"tools":             []map[string]any{{"googleSearch": map[string]any{}}},
	}
	if n.effort != "" {
		thinking := map[string]any{"thinkingLevel": strings.ToUpper(n.effort)}
		if strings.HasPrefix(n.model, "gemini-2.5-") {
			budgets := map[string]int{"low": 1024, "medium": 8192, "high": 24576}
			thinking = map[string]any{"thinkingBudget": budgets[n.effort]}
		}
		body["generationConfig"] = map[string]any{"thinkingConfig": thinking}
	}
	var response struct {
		Candidates []struct {
			FinishReason string
			Content      struct {
				Parts []struct {
					Text    string
					Thought bool
				}
			}
			GroundingMetadata struct {
				WebSearchQueries []string
				SearchEntryPoint struct{ RenderedContent string }
				GroundingChunks  []struct{ Web struct{ URI, Title string } }
			}
		}
		UsageMetadata *struct{ PromptTokenCount, CandidatesTokenCount, ThoughtsTokenCount, TotalTokenCount int }
	}
	var answer GoogleAnswer
	err := n.request(ctx, endpoint, body, &response, func(rec *llm.CallRecord) error {
		if u := response.UsageMetadata; u != nil {
			output := u.CandidatesTokenCount + u.ThoughtsTokenCount
			rec.Usage = &llm.Usage{Input: &u.PromptTokenCount, Output: &output, Total: &u.TotalTokenCount}
		}
		if len(response.Candidates) == 0 {
			return errors.New("Gemini returned no answer")
		}
		c := response.Candidates[0]
		for _, part := range c.Content.Parts {
			if !part.Thought {
				answer.Text += part.Text
			}
		}
		ground := c.GroundingMetadata
		answer.Suggestions = ground.SearchEntryPoint.RenderedContent
		for _, chunk := range ground.GroundingChunks {
			answer.addSource(chunk.Web.Title, chunk.Web.URI)
		}
		if c.FinishReason != "STOP" || answer.Text == "" || (len(answer.Sources) == 0 && len(ground.WebSearchQueries) == 0) {
			return errors.New("Gemini did not return a Google Search answer")
		}
		return nil
	})
	return answer, err
}

type GoogleAnswer struct {
	GroundedAnswer
	Suggestions string `json:"suggestions,omitempty"`
}
