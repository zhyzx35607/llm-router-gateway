package gateway

import (
	"encoding/json"
	"errors"

	"github.com/zhyzx35607/llm-router-gateway/gateway/request_preview"
)

func routingContextLength(input map[string]json.RawMessage) (int, error) {
	if value, exists := input["context_length"]; exists {
		var length *int
		if err := json.Unmarshal(value, &length); err != nil || length == nil || *length < 0 {
			return 0, errors.New("context_length 必须是大于或等于 0 的整数")
		}
		return *length, nil
	}
	var messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	_ = json.Unmarshal(input["messages"], &messages)
	textMessages := make([]request_preview.Message, 0, len(messages))
	for _, message := range messages {
		var text string
		if err := json.Unmarshal(message.Content, &text); err != nil {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			_ = json.Unmarshal(message.Content, &parts)
			for _, part := range parts {
				if part.Type == "text" || part.Type == "input_text" {
					text += part.Text
				}
			}
		}
		textMessages = append(textMessages, request_preview.Message{Role: message.Role, Content: text})
	}
	estimate, _ := request_preview.Estimate(textMessages, 0, nil)
	return estimate.InputTokens, nil
}
