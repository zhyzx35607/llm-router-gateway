// Package request_replay captures the generation inputs needed to repeat a
// chat completion through the gateway.
package request_replay

import (
	"encoding/json"
)

const maxSnapshotBytes = 1 << 20

var generationFields = []string{
	"temperature", "top_p", "max_tokens", "max_completion_tokens", "n", "stop",
	"presence_penalty", "frequency_penalty", "seed", "response_format", "tools",
	"tool_choice", "parallel_tool_calls", "stream", "stream_options", "reasoning_effort",
	"service_tier", "verbosity", "logprobs", "top_logprobs",
}

// Capture returns the model, profile, messages, and supported generation
// parameters from an accepted request. Routing-only fields are normalized to
// the values used by the gateway.
func Capture(input map[string]json.RawMessage, model, profile string) json.RawMessage {
	request := make(map[string]json.RawMessage, len(generationFields)+3)
	request["model"], _ = json.Marshal(model)
	if profile != "" {
		request["router_profile"], _ = json.Marshal(profile)
	}
	for _, field := range append([]string{"messages"}, generationFields...) {
		if value, exists := input[field]; exists {
			request[field] = append(json.RawMessage(nil), value...)
		}
	}
	encoded, _ := json.Marshal(request)
	if len(encoded) > maxSnapshotBytes {
		return nil
	}
	return encoded
}
