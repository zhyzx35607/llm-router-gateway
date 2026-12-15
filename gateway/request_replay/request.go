// Package request_replay captures the generation inputs needed to repeat a
// chat completion through the gateway.
package request_replay

import (
	"encoding/json"
)

const maxSnapshotBytes = 1 << 20

// Capture returns the model, profile, and upstream parameters from an accepted
// request. The model and provider pin the route used for this history record,
// independent of later preset changes.
func Capture(input map[string]json.RawMessage, model, profile, provider string) json.RawMessage {
	request := make(map[string]json.RawMessage, len(input)+3)
	request["model"], _ = json.Marshal(model)
	if profile != "" && provider == "" {
		request["router_profile"], _ = json.Marshal(profile)
	}
	if provider != "" {
		request["router_provider"], _ = json.Marshal(provider)
	}
	for field, value := range input {
		if field == "model" || field == "router_profile" || field == "router_preset" || field == "router_provider" {
			continue
		}
		request[field] = append(json.RawMessage(nil), value...)
	}
	encoded, _ := json.Marshal(request)
	clean, err := SanitizeRequestJSON(encoded)
	if err != nil || len(clean) > maxSnapshotBytes {
		return nil
	}
	return clean
}
