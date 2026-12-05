package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResponsesContinuesToolsWithStatelessReasoning(t *testing.T) {
	var requests []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		requests = append(requests, body)
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer key" {
			t.Error("wrong endpoint or key")
		}
		if len(requests) == 1 {
			io.WriteString(w, `{"status":"completed","output":[{"type":"reasoning","id":"rs_1","encrypted_content":"opaque","summary":[]},{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read","arguments":"{}"}]}`)
		} else {
			io.WriteString(w, `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":12,"output_tokens":4,"total_tokens":16,"output_tokens_details":{"reasoning_tokens":3}}}`)
		}
	}))
	defer srv.Close()
	client := NewDirect("openai", srv.URL, "key")
	req := Request{Model: "test", Tools: []Tool{{Name: "read"}}, ToolChoice: "required", Messages: []Message{{Role: "user", Content: "read image"}}, Files: []Attachment{{Name: "test.png", MIME: "image/png", Data: []byte{1}}}, MaxTokens: 1024}
	reply, err := client.Complete(context.Background(), req)
	if err != nil || len(reply.Calls) != 1 || reply.Calls[0].ID != "call_1" {
		t.Fatalf("initial result: %+v %v", reply, err)
	}
	req.Messages = append(req.Messages, reply.AssistantMessage(), Message{Role: "tool", CallID: "call_1", Content: "found"})
	req.JSON = true
	reply, err = client.Complete(context.Background(), req)
	if err != nil || reply.Content != "answer" || reply.FinishReason != "length" || reply.Usage == nil || *reply.Usage.Input != 12 || *reply.Usage.OutputDetails.Reasoning != 3 {
		t.Fatalf("final result: %+v %v", reply, err)
	}
	first := requests[0]
	if first["store"] != false || first["max_output_tokens"] != float64(1024) || first["tool_choice"] != "required" || first["tools"].([]any)[0].(map[string]any)["strict"] != false {
		t.Errorf("first body: %v", first)
	}
	parts := first["input"].([]any)[0].(map[string]any)["content"].([]any)
	if parts[1].(map[string]any)["image_url"] != "data:image/png;base64,AQ==" {
		t.Error("missing image input")
	}
	second := requests[1]["input"].([]any)
	if len(second) != 4 || second[1].(map[string]any)["encrypted_content"] != "opaque" || second[2].(map[string]any)["call_id"] != "call_1" || second[3].(map[string]any)["output"] != "found" {
		t.Errorf("continuation: %v", second)
	}
}
