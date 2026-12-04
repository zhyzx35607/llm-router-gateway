package request_preview

import "testing"

func TestEstimateCountsConversationAndCalculatesConfiguredCostRange(t *testing.T) {
	preview, err := Estimate(
		[]Message{{Role: "user", Content: "Hello there!"}},
		500,
		[]Model{
			{ID: "fast", Name: "Fast", InputCostPerMillion: 0.1, OutputCostPerMillion: 0.2},
			{ID: "unpriced", Name: "Unpriced"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if preview.InputTokens != 11 || preview.MaxOutputTokens != 500 {
		t.Fatalf("unexpected counts: input=%d output=%d", preview.InputTokens, preview.MaxOutputTokens)
	}
	if preview.Currency != "USD" || preview.CountingMethod == "" || preview.Limitations == "" {
		t.Fatalf("counting or currency metadata missing: %+v", preview)
	}
	priced := preview.Models[0]
	if priced.InputCost == nil || *priced.InputCost != 0.0000011 || priced.OutputCostMin == nil || *priced.OutputCostMin != 0 || priced.OutputCostMax == nil || *priced.OutputCostMax != 0.0001 || priced.TotalCostMin == nil || *priced.TotalCostMin != 0.0000011 || priced.TotalCostMax == nil || *priced.TotalCostMax != 0.0001011 {
		t.Fatalf("unexpected cost range: %+v", priced)
	}
	unpriced := preview.Models[1]
	if unpriced.InputPricingAvailable || unpriced.OutputPricingAvailable || unpriced.InputCost != nil || unpriced.OutputCostMin != nil || unpriced.OutputCostMax != nil || unpriced.TotalCostMin != nil || unpriced.TotalCostMax != nil {
		t.Fatalf("missing pricing should remain unavailable: %+v", unpriced)
	}
}
