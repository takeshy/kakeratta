package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The point of declaring tools is that the model acts instead of describing an
// action, so what goes out and what comes back both have to survive the trip.
func TestToolsGoOutAndCallsComeBack(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"","tool_calls":[
			{"id":"c1","type":"function","function":{"name":"schedule","arguments":"{\"at\":\"2026-09-16T21:30:00+09:00\"}"}}
		]}}]}`)
	}))
	defer server.Close()

	reply, err := New(server.URL, "").Complete(context.Background(), Request{
		Model:      "test",
		ToolChoice: "required",
		Tools: []Tool{{Name: "schedule", Description: "自分を起こす時刻を登録する",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{
				"at": map[string]any{"type": "string"},
			}}}},
		Messages: []Message{{Role: "user", Content: "今日の21:30からドラマを見る"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.Calls) != 1 || reply.Calls[0].Name != "schedule" || reply.Calls[0].ID != "c1" {
		t.Fatalf("calls = %+v", reply.Calls)
	}
	if reply.Calls[0].Args != `{"at":"2026-09-16T21:30:00+09:00"}` {
		t.Fatalf("arguments = %q", reply.Calls[0].Args)
	}
	if sent["tool_choice"] != "required" {
		t.Fatalf("tool_choice = %v", sent["tool_choice"])
	}
	tools, _ := sent["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", sent["tools"])
	}
	function, _ := tools[0].(map[string]any)["function"].(map[string]any)
	if function["name"] != "schedule" || function["parameters"] == nil {
		t.Fatalf("function = %v", function)
	}
}

// A tool exchange hands the model its own calls back and the results beside
// them; both have shapes the API insists on.
func TestAToolExchangeIsSentBackInTheRightShape(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"わかりました"}}]}`)
	}))
	defer server.Close()

	reply, err := New(server.URL, "").Complete(context.Background(), Request{
		Model: "test",
		Messages: []Message{
			{Role: "user", Content: "登録して"},
			{Role: "assistant", Calls: []ToolCall{{ID: "c1", Name: "schedule", Args: `{"at":"x"}`}}},
			{Role: "tool", CallID: "c1", Content: "schedule s_1 を置きました"},
		},
	})
	if err != nil || reply.Content != "わかりました" {
		t.Fatalf("reply = %+v (%v)", reply, err)
	}
	messages, _ := sent["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("messages = %v", messages)
	}
	assistant, _ := messages[1].(map[string]any)
	calls, _ := assistant["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("assistant = %v", assistant)
	}
	call, _ := calls[0].(map[string]any)
	if call["type"] != "function" || call["id"] != "c1" {
		t.Fatalf("call = %v", call)
	}
	if function, _ := call["function"].(map[string]any); function["name"] != "schedule" || function["arguments"] != `{"at":"x"}` {
		t.Fatalf("function = %v", call["function"])
	}
	result, _ := messages[2].(map[string]any)
	if result["role"] != "tool" || result["tool_call_id"] != "c1" {
		t.Fatalf("result = %v", result)
	}
	// An ordinary message carries neither, or a provider will refuse it.
	first, _ := messages[0].(map[string]any)
	if _, ok := first["tool_calls"]; ok {
		t.Fatalf("a plain message carried tool_calls: %v", first)
	}
	if _, ok := first["tool_call_id"]; ok {
		t.Fatalf("a plain message carried tool_call_id: %v", first)
	}
}

func TestGeminiToolContinuation(t *testing.T) {
	var round int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		round++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["chat_template_kwargs"] != nil || body["provider"] != nil || body["reasoning"] != nil {
			t.Error("foreign provider options")
		}
		if round == 2 {
			messages := body["messages"].([]any)
			assistant := messages[1].(map[string]any)
			call := assistant["tool_calls"].([]any)[0].(map[string]any)
			if extra, _ := json.Marshal(call["extra_content"]); string(extra) != `{"google":{"thought_signature":"opaque"}}` {
				t.Errorf("signature lost: %s", extra)
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"done"}}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"1","extra_content":{"google":{"thought_signature":"opaque"}},"function":{"name":"read","arguments":"{}"}}]}}]}`)
	}))
	defer srv.Close()
	c := NewDirect("gemini", srv.URL, "test")
	thinking := true
	req := Request{Model: "test", MaxTokens: 1024, Thinking: &thinking, Messages: []Message{{Role: "user", Content: "Read"}}, Tools: []Tool{{Name: "read"}}, ToolChoice: "required"}
	reply, err := c.Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.Messages = append(req.Messages, reply.AssistantMessage(), Message{Role: "tool", CallID: "1", Content: "result"})
	if text, err := c.Chat(context.Background(), req); err != nil || text != "done" {
		t.Fatalf("continuation: %q %v", text, err)
	}
}

func TestOpenRouterToolLoopKeepsReasoningWithItsModel(t *testing.T) {
	const details = `[{"type":"reasoning.encrypted","data":"opaque","index":0}]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"reasoning_details":`+details+`,"tool_calls":[{"id":"c","function":{"name":"read","arguments":"{}"}}]}}]}`)
	}))
	defer server.Close()
	client := NewOpenRouter(server.URL, "test")
	const reader = "deepseek/deepseek-v4.1-flash-1017"
	reply, err := client.Complete(t.Context(), Request{Model: reader, Tools: []Tool{{Name: "read"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{reader, "other/high"} {
		req := Request{Model: model, Messages: []Message{reply.AssistantMessage(), {Role: "tool", CallID: "c", Content: "result"}}}
		sent := client.chatBody(req)["messages"].([]any)[0].(map[string]any)
		got, _ := json.Marshal(sent["reasoning_details"])
		if (model == reader && string(got) != details) || (model != reader && sent["reasoning_details"] != nil) || sent["tool_calls"] == nil {
			t.Fatalf("unexpected continuation for %s", model)
		}
	}
}
