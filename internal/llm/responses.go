package llm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// Output items belong to one model and live only for the duration of the tool loop.
type responseContinuation struct {
	model            string
	items            []json.RawMessage
	reasoningDetails []json.RawMessage
	reasoning        string
}

func responsesBody(req Request) map[string]any {
	input := make([]any, 0, len(req.Messages))
	for i, m := range req.Messages {
		if m.continuation != nil && m.continuation.model == req.Model && len(m.continuation.items) > 0 {
			for _, item := range m.continuation.items {
				input = append(input, item)
			}
			continue
		}
		if m.Role == "tool" {
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.CallID, "output": m.Content})
			continue
		}
		var content any = m.Content
		if m.Role == "user" && i == len(req.Messages)-1 && len(req.Files) > 0 {
			parts := []map[string]any{{"type": "input_text", "text": m.Content}}
			for _, f := range req.Files {
				data := "data:" + f.MIME + ";base64," + base64.StdEncoding.EncodeToString(f.Data)
				if strings.HasPrefix(f.MIME, "image/") {
					parts = append(parts, map[string]any{"type": "input_image", "image_url": data})
				} else {
					parts = append(parts, map[string]any{"type": "input_file", "filename": f.Name, "file_data": data})
				}
			}
			content = parts
		}
		if m.Content != "" || len(m.Calls) == 0 {
			input = append(input, map[string]any{"role": m.Role, "content": content})
		}
		for _, call := range m.Calls {
			input = append(input, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": call.Args})
		}
	}
	body := map[string]any{"model": req.Model, "input": input, "store": false, "include": []string{"reasoning.encrypted_content"}}
	if req.ReasoningEffort != "" {
		body["reasoning"] = map[string]string{"effort": req.ReasoningEffort}
	}
	if req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if req.JSON {
		body["text"] = map[string]any{"format": map[string]string{"type": "json_object"}}
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			fn := tool.function()
			fn["type"], fn["strict"] = "function", false
			tools = append(tools, fn)
		}
		body["tools"] = tools
		if req.ToolChoice != "" {
			body["tool_choice"] = req.ToolChoice
		}
	}
	return body
}

func readResponse(raw []byte, model string, record *CallRecord) (Reply, error) {
	var response struct {
		Status     string
		Error      *struct{ Message string }
		Incomplete struct{ Reason string } `json:"incomplete_details"`
		Output     []json.RawMessage
		Usage      *struct {
			Input        *int `json:"input_tokens"`
			Output       *int `json:"output_tokens"`
			Total        *int `json:"total_tokens"`
			InputDetails *struct {
				Cached *int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			OutputDetails *struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		}
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		record.Outcome = "decode_error"
		return Reply{}, err
	}
	if u := response.Usage; u != nil {
		record.Usage = &Usage{Input: u.Input, Output: u.Output, Total: u.Total, InputDetails: u.InputDetails, OutputDetails: u.OutputDetails}
	}
	if response.Error != nil {
		record.Outcome = "provider_error"
		return Reply{}, errors.New(response.Error.Message)
	}
	reply := Reply{Usage: record.Usage, FinishReason: "stop", continuation: &responseContinuation{model: model, items: response.Output}}
	switch response.Status {
	case "incomplete":
		reply.FinishReason = response.Incomplete.Reason
		if reply.FinishReason == "max_output_tokens" {
			reply.FinishReason = "length"
		}
	case "completed":
		if len(response.Output) == 0 {
			record.Outcome = "empty_choices"
			return Reply{}, errors.New("応答が空です")
		}
	default:
		record.Outcome = "provider_error"
		return Reply{}, errors.New("Unexpected OpenAI response status: " + response.Status)
	}
	var content strings.Builder
	for _, rawItem := range response.Output {
		var item struct {
			Type, Name, Arguments string
			CallID                string `json:"call_id"`
			Content               []struct{ Type, Text string }
		}
		if err := json.Unmarshal(rawItem, &item); err != nil {
			record.Outcome = "decode_error"
			return Reply{}, err
		}
		switch item.Type {
		case "function_call":
			reply.Calls = append(reply.Calls, ToolCall{ID: item.CallID, Name: item.Name, Args: item.Arguments})
		case "message":
			for _, part := range item.Content {
				if part.Type == "output_text" {
					content.WriteString(part.Text)
				}
			}
		}
	}
	reply.Content = content.String()
	if len(reply.Calls) > 0 && response.Status == "completed" {
		reply.FinishReason = "tool_calls"
	}
	record.FinishReason, record.Outcome = reply.FinishReason, "success"
	return reply, nil
}
