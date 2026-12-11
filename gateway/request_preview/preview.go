// Package request_preview estimates conversation size and cost without contacting providers.
package request_preview

import (
	"errors"
	"unicode/utf8"
)

const (
	CountingMethod = "Character heuristic: about 4 Unicode characters per token, plus 4 tokens per message and 3 per conversation."
	Limitations    = "Approximate only; provider tokenizers and request formatting can differ. Image and tool payloads are not counted."
)

// Message is the text portion of one OpenAI-style conversation message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Model is the pricing and display metadata needed for a cost estimate.
type Model struct {
	ID                     string  `json:"id"`
	Name                   string  `json:"name"`
	Provider               string  `json:"provider"`
	Route                  string  `json:"route"`
	InputCostPerMillion    float64 `json:"input_cost_per_million"`
	OutputCostPerMillion   float64 `json:"output_cost_per_million"`
	InputPricingAvailable  bool    `json:"input_pricing_available"`
	OutputPricingAvailable bool    `json:"output_pricing_available"`
}

// ModelEstimate contains null costs when the matching configured rate is unavailable.
type ModelEstimate struct {
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	Provider               string   `json:"provider"`
	Route                  string   `json:"route"`
	InputCost              *float64 `json:"input_cost"`
	OutputCostMin          *float64 `json:"output_cost_min"`
	OutputCostMax          *float64 `json:"output_cost_max"`
	TotalCostMin           *float64 `json:"total_cost_min"`
	TotalCostMax           *float64 `json:"total_cost_max"`
	InputPricingAvailable  bool     `json:"input_pricing_available"`
	OutputPricingAvailable bool     `json:"output_pricing_available"`
}

// Preview is the same estimate representation used by the CLI and dashboard.
type Preview struct {
	InputTokens     int             `json:"input_tokens"`
	MaxOutputTokens int             `json:"max_output_tokens"`
	CountingMethod  string          `json:"counting_method"`
	Limitations     string          `json:"limitations"`
	Currency        string          `json:"currency"`
	Models          []ModelEstimate `json:"models"`
}

// Estimate returns an approximate input token count and configured USD cost ranges.
func Estimate(messages []Message, maxOutput int, models []Model) (Preview, error) {
	if maxOutput < 0 {
		return Preview{}, errors.New("max output tokens must be zero or greater")
	}
	chars := 0
	for _, message := range messages {
		chars += utf8.RuneCountInString(message.Role) + utf8.RuneCountInString(message.Content)
	}
	inputTokens := (chars+3)/4 + len(messages)*4 + 3
	preview := Preview{
		InputTokens: inputTokens, MaxOutputTokens: maxOutput,
		CountingMethod: CountingMethod, Limitations: Limitations, Currency: "USD",
		Models: make([]ModelEstimate, 0, len(models)),
	}
	for _, model := range models {
		item := ModelEstimate{ID: model.ID, Name: model.Name, Provider: model.Provider, Route: model.Route}
		if model.InputPricingAvailable || model.InputCostPerMillion > 0 {
			item.InputPricingAvailable = true
			item.InputCost = cost(float64(inputTokens), model.InputCostPerMillion)
		}
		if model.OutputPricingAvailable || model.OutputCostPerMillion > 0 {
			item.OutputPricingAvailable = true
			item.OutputCostMin = floatPointer(0)
			item.OutputCostMax = cost(float64(maxOutput), model.OutputCostPerMillion)
		}
		if item.InputPricingAvailable && item.OutputPricingAvailable {
			item.TotalCostMin = floatPointer(*item.InputCost + *item.OutputCostMin)
			item.TotalCostMax = floatPointer(*item.InputCost + *item.OutputCostMax)
		}
		preview.Models = append(preview.Models, item)
	}
	return preview, nil
}

func cost(tokens, ratePerMillion float64) *float64 {
	return floatPointer(tokens * ratePerMillion / 1_000_000)
}

func floatPointer(value float64) *float64 { return &value }
