// Package route_usage_summary summarizes saved requests for configured route targets.
package route_usage_summary

import (
	"sort"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

// Target identifies a configured route target by provider and model alias.
type Target struct {
	Provider string
	Model    string
}

// Row summarizes saved requests for one configured target.
type Row struct {
	Provider     string
	Model        string
	Requests     int
	LastCalledAt string
	HasRecords   bool
}

// Summarize returns one row per configured target, sorted by provider and model.
// Each saved record is one request and is matched by its top-level provider and
// configured model alias; fallback attempts are not counted separately.
func Summarize(records []usage_costs.Record, targets []Target) []Row {
	rows := make([]Row, len(targets))
	indexes := make(map[Target]int, len(targets))
	lastCalled := make([]time.Time, len(targets))
	for index, target := range targets {
		rows[index] = Row{Provider: target.Provider, Model: target.Model}
		indexes[target] = index
	}

	for _, record := range records {
		index, ok := indexes[Target{Provider: record.Provider, Model: record.Model}]
		if !ok {
			continue
		}

		row := &rows[index]
		row.Requests++
		row.HasRecords = true
		createdAt, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil || (!lastCalled[index].IsZero() && !createdAt.After(lastCalled[index])) {
			continue
		}
		lastCalled[index] = createdAt
		row.LastCalledAt = createdAt.UTC().Format(time.RFC3339Nano)
	}

	sort.Slice(rows, func(left, right int) bool {
		if rows[left].Provider != rows[right].Provider {
			return rows[left].Provider < rows[right].Provider
		}
		return rows[left].Model < rows[right].Model
	})

	return rows
}
