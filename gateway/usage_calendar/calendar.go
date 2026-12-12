// Package usage_calendar exposes the existing gateway usage log to the
// date-filtered calendar endpoint without duplicating aggregation or pricing.
package usage_calendar

import (
	"io"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

// TimeZone is the calendar's reporting timezone. The usage log groups dates
// using this timezone so API filters, charts, and exports agree.
const TimeZone = "UTC"

// Repository is the existing usage log and model-rate configuration.
type Repository interface {
	Summary(from, to string) ([]usage_costs.DailyModel, error)
	Requests(from, to, model string) ([]usage_costs.RequestDetail, error)
	Prices() []usage_costs.Price
	SetPrice(usage_costs.Price) error
}

// DailyModel is the gateway's per-day, per-provider, per-model aggregate.
type DailyModel = usage_costs.DailyModel

// Request is a completed gateway request with its current cost estimate.
type Request = usage_costs.RequestDetail

// Price is a USD-per-1,000-token model rate.
type Price = usage_costs.Price

// Calendar delegates date filtering, aggregation, and pricing to the gateway's
// existing usage store.
type Calendar struct {
	repository Repository
}

// New creates a calendar backed by the gateway's usage repository.
func New(repository Repository) *Calendar {
	return &Calendar{repository: repository}
}

// Summary returns daily model totals for inclusive UTC dates and optionally
// narrows them to one model. Empty bounds include all stored dates.
func Summary(repository Repository, from, to, model string) ([]DailyModel, error) {
	rows, err := repository.Summary(from, to)
	model = strings.TrimSpace(model)
	if err != nil || model == "" {
		return rows, err
	}
	filtered := rows[:0]
	for _, row := range rows {
		if row.Model == model {
			filtered = append(filtered, row)
		}
	}
	return filtered, nil
}

// Summary returns daily model totals for inclusive UTC dates. Empty bounds
// include all stored dates.
func (c *Calendar) Summary(from, to string) ([]DailyModel, error) {
	return Summary(c.repository, from, to, "")
}

// SummaryForModel returns daily model totals filtered to a selected model.
func (c *Calendar) SummaryForModel(from, to, model string) ([]DailyModel, error) {
	return Summary(c.repository, from, to, model)
}

// Requests returns request details for inclusive UTC dates and an optional
// model name.
func (c *Calendar) Requests(from, to, model string) ([]Request, error) {
	return c.repository.Requests(from, to, model)
}

// Prices returns the configured per-model rates used by the report.
func (c *Calendar) Prices() []Price {
	return c.repository.Prices()
}

// SetPrice creates, replaces, or removes a model rate in the shared usage
// store. Rates use USD per 1,000 input and output tokens.
func (c *Calendar) SetPrice(price Price) error {
	return c.repository.SetPrice(price)
}

// WriteCSV exports the same aggregate rows returned by Summary. Unavailable
// token or cost values stay blank in the file.
func WriteCSV(writer io.Writer, rows []DailyModel) error {
	return usage_costs.WriteCSV(writer, rows)
}
