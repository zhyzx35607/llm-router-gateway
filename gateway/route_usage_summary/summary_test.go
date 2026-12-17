package route_usage_summary

import (
	"reflect"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestSummarizeCountsSavedRecordsByTopLevelProviderAndModel(t *testing.T) {
	records := []usage_costs.Record{{
		CreatedAt: "2026-12-15T10:00:00Z",
		Provider:  "requested-provider",
		Model:     "requested-model",
		Attempts: []route_journey.Attempt{
			{Provider: "primary", Model: "primary-alias", UpstreamModel: "primary-upstream", Outcome: "failed"},
			{Provider: "backup", Model: "backup-alias", UpstreamModel: "backup-upstream", Outcome: "completed"},
		},
	}}
	targets := []Target{
		{Provider: "backup", Model: "backup-alias"},
		{Provider: "requested-provider", Model: "requested-model"},
		{Provider: "primary", Model: "primary-alias"},
	}

	rows := Summarize(records, targets)
	want := []Row{
		{Provider: "backup", Model: "backup-alias"},
		{Provider: "primary", Model: "primary-alias"},
		{Provider: "requested-provider", Model: "requested-model", Requests: 1, LastCalledAt: "2026-12-15T10:00:00Z", HasRecords: true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("Summarize() = %+v, want %+v", rows, want)
	}
}

func TestSummarizeKeepsLatestTimeAndIncludesEmptyTargetsInSortedOrder(t *testing.T) {
	records := []usage_costs.Record{
		{CreatedAt: "2026-12-15T10:00:00+02:00", Provider: "provider", Model: "model"},
		{CreatedAt: "2026-12-15T08:30:00Z", Provider: "provider", Model: "model"},
		{CreatedAt: "2026-12-15T09:00:00Z", Provider: "provider", Model: "other"},
		{CreatedAt: "2026-12-15T11:00:00Z", Provider: "outside", Model: "model"},
	}
	targets := []Target{
		{Provider: "z-provider", Model: "empty"},
		{Provider: "provider", Model: "model"},
		{Provider: "provider", Model: "empty"},
	}

	rows := Summarize(records, targets)
	want := []Row{
		{Provider: "provider", Model: "empty"},
		{Provider: "provider", Model: "model", Requests: 2, LastCalledAt: "2026-12-15T08:30:00Z", HasRecords: true},
		{Provider: "z-provider", Model: "empty"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("Summarize() = %+v, want %+v", rows, want)
	}
}
