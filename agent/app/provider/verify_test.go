package provider

import (
	"encoding/json"
	"testing"
)

func TestBuildVerifyRequestWithMaxTokens(t *testing.T) {
	t.Run("default uses 16", func(t *testing.T) {
		req := BuildVerifyRequest("custom", "openai-completions", "", "http://127.0.0.1:18080/v1", "k", "deepseek")
		var payload map[string]interface{}
		if err := json.Unmarshal(req.Body, &payload); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		if got, ok := payload["max_tokens"].(float64); !ok || int(got) != defaultVerifyMaxTokens {
			t.Fatalf("max_tokens = %v, want %d", payload["max_tokens"], defaultVerifyMaxTokens)
		}
	})

	t.Run("custom maxTokens applies to openai, anthropic and responses", func(t *testing.T) {
		cases := []struct {
			apiType string
			field   string
		}{
			{"openai-completions", "max_tokens"},
			{"anthropic-messages", "max_tokens"},
			{"openai-responses", "max_output_tokens"},
		}
		for _, tc := range cases {
			req := BuildVerifyRequestWithMaxTokens("custom", tc.apiType, "", "https://example.test/v1", "k", "model-x", 128)
			var payload map[string]interface{}
			if err := json.Unmarshal(req.Body, &payload); err != nil {
				t.Fatalf("%s unmarshal body: %v", tc.apiType, err)
			}
			if got, ok := payload[tc.field].(float64); !ok || int(got) != 128 {
				t.Fatalf("%s %s = %v, want 128", tc.apiType, tc.field, payload[tc.field])
			}
		}
	})

	t.Run("non-positive falls back to default", func(t *testing.T) {
		req := BuildVerifyRequestWithMaxTokens("custom", "openai-completions", "", "https://example.test/v1", "k", "model-x", 0)
		var payload map[string]interface{}
		if err := json.Unmarshal(req.Body, &payload); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		if got, ok := payload["max_tokens"].(float64); !ok || int(got) != defaultVerifyMaxTokens {
			t.Fatalf("max_tokens = %v, want %d", payload["max_tokens"], defaultVerifyMaxTokens)
		}
	})
}
