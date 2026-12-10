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
	"service_tier", "verbosity", "logprobs", "top_logprobs", "logit_bias",
	"functions", "function_call", "modalities", "audio",
}

// Capture returns the model, profile, messages, and supported generation
// parameters from an accepted request. The model and provider pin the route
// used for this history record, independent of later preset changes.
func Capture(input map[string]json.RawMessage, model, profile, provider string) json.RawMessage {
	request := make(map[string]json.RawMessage, len(generationFields)+4)
	request["model"], _ = json.Marshal(model)
	if profile != "" && provider == "" {
		request["router_profile"], _ = json.Marshal(profile)
	}
	if provider != "" {
		request["router_provider"], _ = json.Marshal(provider)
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
