package gateway

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/request_preview"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRequestCostEstimateUsesConfiguredPricesAndKeepsUnpricedModels(t *testing.T) {
	config := testConfig("http://127.0.0.1:1", "")
	config.Providers[0].Models = []ModelConfig{{Alias: "shared", Model: "upstream-a"}}
	config.Providers = append(config.Providers,
		Provider{
			Name: "second", BaseURL: "http://127.0.0.1:1/v1",
			Models: []ModelConfig{{Alias: "shared", Model: "upstream-b", InputCostPer1KTokens: costRate(0.3), OutputCostPer1KTokens: costRate(0.4)}},
		},
		Provider{
			Name: "third", BaseURL: "http://127.0.0.1:1/v1",
			Models: []ModelConfig{{Alias: "free", Model: "upstream-c"}},
		},
		Provider{
			Name: "fourth", BaseURL: "http://127.0.0.1:1/v1",
			Models: []ModelConfig{{Alias: "zero", Model: "upstream-d"}},
		},
	)
	g := New(config)
	if err := g.usageCosts.SetPrice(usage_costs.Price{
		Model: "shared", InputUSDPer1K: costRate(0.05), OutputUSDPer1K: costRate(0.1),
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.usageCosts.SetPrice(usage_costs.Price{
		Model: "zero", Provider: "fourth", InputUSDPer1K: costRate(0), OutputUSDPer1K: costRate(0),
	}); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/dashboard/api/request-cost-estimator/estimate", strings.NewReader(`{"prompt":"hello","max_output_tokens":50}`))
	g.handleRequestCostEstimate(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("estimate status = %d, body: %s", recorder.Code, recorder.Body.String())
	}
	var preview request_preview.Preview
	if err := json.Unmarshal(recorder.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.InputTokens != 10 || preview.MaxOutputTokens != 50 || len(preview.Models) != 4 {
		t.Fatalf("preview input/output tokens/models = %d/%d/%d", preview.InputTokens, preview.MaxOutputTokens, len(preview.Models))
	}
	if preview.Models[0].ID != modelCompareID(g.modelList[0]) || preview.Models[0].Provider != "test-upstream" ||
		preview.Models[1].ID != modelCompareID(g.modelList[1]) || preview.Models[1].Provider != "second" {
		t.Fatalf("preview model identities = %+v", preview.Models)
	}
	if preview.Models[0].TotalCostMax == nil || math.Abs(*preview.Models[0].TotalCostMax-0.0055) > 1e-12 {
		t.Fatalf("providerless price was not used for first model: %+v", preview.Models[0])
	}
	if preview.Models[1].TotalCostMax == nil || math.Abs(*preview.Models[1].TotalCostMax-0.023) > 1e-12 {
		t.Fatalf("provider-specific price was not preferred: %+v", preview.Models[1])
	}
	if preview.Models[2].InputPricingAvailable || preview.Models[2].TotalCostMax != nil {
		t.Fatalf("unpriced configured model should remain visible without a cost: %+v", preview.Models[2])
	}
	if !preview.Models[3].InputPricingAvailable || !preview.Models[3].OutputPricingAvailable ||
		preview.Models[3].TotalCostMin == nil || *preview.Models[3].TotalCostMin != 0 ||
		preview.Models[3].TotalCostMax == nil || *preview.Models[3].TotalCostMax != 0 {
		t.Fatalf("configured zero-price model should have a zero cost estimate: %+v", preview.Models[3])
	}

	for _, invalidLimit := range []string{`0`, `1000001`} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/dashboard/api/request-cost-estimator/estimate", strings.NewReader(`{"prompt":"hello","max_output_tokens":`+invalidLimit+`}`))
		g.handleRequestCostEstimate(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("max_output_tokens %s status = %d, want %d", invalidLimit, recorder.Code, http.StatusBadRequest)
		}
	}
}
