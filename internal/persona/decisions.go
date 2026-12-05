package persona

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/takeshy/kakeratta/internal/llm"
	"github.com/takeshy/kakeratta/internal/store"
)

const (
	openRouterDecisionsURL = "https://openrouter.ai/api/alpha/decisions"
	jevModel               = store.OpenRouterRouter
)

type decisionsAPI struct {
	provider, endpoint, model string
	maxQuestions              int
}

func routingDecisionsAPI(settings store.Settings) (decisionsAPI, bool) {
	if settings.OpenRouterMode {
		return decisionsAPI{"openrouter", openRouterDecisionsURL, jevModel, 0}, jevConfigured(settings)
	}
	// An explicit router is a normal inference model, even if its ID is also
	// accepted by Decisions (e.g. gpt-6-luna on OpenAI).
	if settings.ProviderProfiles[settings.ChatProvider].RouterModel != "" {
		return decisionsAPI{}, false
	}
	model := store.DecisionModel(settings.ChatProvider)
	switch settings.ChatProvider {
	case "openai":
		return decisionsAPI{"openai", store.OpenAIBaseURL + "/decisions", model, 400}, true
	case "gemini":
		return decisionsAPI{"gemini", "https://generativelanguage.googleapis.com/v1beta/decisions", model, 1000}, true
	default:
		return decisionsAPI{}, false
	}
}

// RouteJev runs a Jev choice for each subject in one OpenRouter request.
func RouteJev(ctx context.Context, endpoint, key string, skills []Skill, thread []Entryish, trigger Entryish) Routing {
	api := decisionsAPI{"openrouter", endpoint, jevModel, 0}
	return api.route(ctx, &http.Client{Timeout: 4 * time.Minute}, key, skills, thread, trigger)
}

func (api decisionsAPI) route(ctx context.Context, client *http.Client, key string, skills []Skill, thread []Entryish, trigger Entryish) Routing {
	decision := routeRecord{Severity: "INFO", Message: "routing", Trigger: trigger.ID, Model: api.model}
	defer func() { logRouting(decision) }()
	if len(skills) == 0 || strings.TrimSpace(key) == "" || api.endpoint == "" {
		decision.Severity, decision.Error = "WARNING", "routing is not configured"
		return Routing{Error: decision.Error}
	}
	ctx = llm.WithTrace(ctx, llm.Trace{Trigger: trigger.ID, Wake: "post"})
	input := threadContext(thread, trigger, nil, nil)
	result := Routing{Answered: true, Excluded: map[string]string{}}
	for group := range slices.Chunk(skills, cmp.Or(api.maxQuestions, len(skills))) {
		choices, err := api.evaluate(ctx, client, key, input, group)
		if err != nil {
			decision.Severity, decision.Error = "WARNING", err.Error()
			return Routing{Error: decision.Error}
		}
		for i, skill := range group {
			if choices[i] == "deliver" {
				result.Deliver = append(result.Deliver, skill.ID)
			} else {
				result.Excluded[skill.ID] = ""
			}
		}
	}
	decision.Deliver, decision.ExcludedReasons = result.Deliver, result.Excluded
	return result
}

type decisionAnswer struct{ Name, Type, Choice string }

func (api decisionsAPI) requestBody(input string, skills []Skill) map[string]any {
	body := map[string]any{"model": api.model}
	criteria := map[string]string{"deliver": "担当条件に一致する", "exclude": "担当条件に一致しない"}
	if api.provider == "openai" {
		options := []map[string]string{{"value": "deliver", "description": criteria["deliver"]}, {"value": "exclude", "description": criteria["exclude"]}}
		questions := make([]map[string]any, 0, len(skills))
		for i, skill := range skills {
			questions = append(questions, map[string]any{"name": api.questionName(i, skill.ID), "type": "choice", "instructions": decisionInstructions(skill), "choices": options})
		}
		body["input"], body["questions"] = input, questions
		return body
	}
	questions := map[string]any{}
	for i, skill := range skills {
		questions[api.questionName(i, skill.ID)] = map[string]any{"type": "choice", "instructions": decisionInstructions(skill), "criteria": criteria}
	}
	body["questions"] = questions
	if api.provider == "gemini" {
		body["input"] = []map[string]string{{"type": "text", "text": input}}
	} else {
		body["state"] = input
	}
	return body
}

func (api decisionsAPI) questionName(index int, skillID string) string {
	if api.provider == "openrouter" {
		return skillID
	}
	return fmt.Sprintf("q%d", index)
}

func decisionInstructions(skill Skill) string {
	return routingConditions + "\nこの担当条件に今回の対象発言が一致しますか？ 担当条件: " + skill.Domain
}

func (api decisionsAPI) evaluate(ctx context.Context, client *http.Client, key, input string, skills []Skill) ([]string, error) {
	body, err := json.Marshal(api.requestBody(input, skills))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if api.provider == "gemini" {
		req.Header.Set("x-goog-api-key", strings.TrimSpace(key))
	} else {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	}
	record := llm.NewCallRecord(ctx, api.endpoint, api.model, "routing", 1, 1)
	defer record.Log()
	// Keep the provider-specific key on its fixed endpoint, including on redirects.
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := httpClient.Do(req)
	if err != nil {
		record.Outcome = "transport_error"
		return nil, fmt.Errorf("the routing call failed: %w", err)
	}
	defer res.Body.Close()
	record.Status = res.StatusCode
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		record.Outcome = "http_error"
		return nil, fmt.Errorf("the routing call failed: HTTP %d", res.StatusCode)
	}
	var result struct {
		Answers json.RawMessage
		Usage   *struct {
			llm.Usage
			InputTokens  *int `json:"input_tokens"`
			OutputTokens *int `json:"output_tokens"`
			GeminiInput  *int `json:"total_input_tokens"`
			GeminiOutput *int `json:"total_output_tokens"`
			InputDetails *struct {
				Cached *int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
		}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		record.Outcome = "read_error"
		return nil, err
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		record.Outcome = "decode_error"
		return nil, err
	}
	if u := result.Usage; u != nil {
		record.Usage = &u.Usage
		record.Usage.Input = cmp.Or(u.InputTokens, u.GeminiInput, u.Input)
		record.Usage.Output = cmp.Or(u.OutputTokens, u.GeminiOutput, u.Output)
		record.Usage.InputDetails = cmp.Or(u.InputDetails, u.Usage.InputDetails)
	}
	answers := map[string]decisionAnswer{}
	record.Outcome = "invalid_routing"
	if api.provider == "openai" {
		var list []decisionAnswer
		if err := json.Unmarshal(result.Answers, &list); err != nil {
			return nil, err
		}
		for _, answer := range list {
			if _, exists := answers[answer.Name]; exists {
				return nil, fmt.Errorf("duplicate routing answer")
			}
			answers[answer.Name] = answer
		}
	} else if err := json.Unmarshal(result.Answers, &answers); err != nil {
		return nil, err
	}
	if len(answers) != len(skills) {
		return nil, fmt.Errorf("incomplete routing response")
	}
	choices := make([]string, len(skills))
	for i, skill := range skills {
		answer := answers[api.questionName(i, skill.ID)]
		typed := answer.Type == "choice" || (api.provider == "openrouter" && answer.Type == "")
		if !typed || (answer.Choice != "deliver" && answer.Choice != "exclude") {
			return nil, fmt.Errorf("missing or invalid routing choice for %s", skill.ID)
		}
		choices[i] = answer.Choice
	}
	record.Outcome = "success"
	return choices, nil
}
