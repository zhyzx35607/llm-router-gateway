// Package project_usage aggregates persisted gateway requests by project,
// UTC date, and model.
package project_usage

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

const (
	dateLayout           = "2006-01-02"
	UncategorizedProject = "未分类"
)

// Daily contains the requests and upstream-reported token totals for one
// project, model, and UTC day. TotalTokens is nil if any request in the row
// lacks upstream total_tokens; a pointer to zero is a reported total of zero.
type Daily struct {
	Date                 string `json:"date"`
	Project              string `json:"project"`
	Model                string `json:"model"`
	Requests             int    `json:"requests"`
	TotalTokens          *int64 `json:"total_tokens"`
	ReportedRequests     int    `json:"reported_requests"`
	UnknownTotalRequests int    `json:"unknown_total_requests"`
	UnreportedRequests   int    `json:"unreported_requests"`
}

// Summary contains totals across all matching requests. TotalTokens is nil if
// any request lacks upstream total_tokens.
type Summary struct {
	Requests             int    `json:"requests"`
	TotalTokens          *int64 `json:"total_tokens"`
	ReportedRequests     int    `json:"reported_requests"`
	UnknownTotalRequests int    `json:"unknown_total_requests"`
	UnreportedRequests   int    `json:"unreported_requests"`
}

// Result is returned by the project usage endpoint.
type Result struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	Project  string   `json:"project"`
	Projects []string `json:"projects"`
	Summary  Summary  `json:"summary"`
	Daily    []Daily  `json:"daily"`
}

// NormalizeProject trims labels and maps blank or legacy labels into the
// uncategorized bucket.
func NormalizeProject(project string) string {
	project = strings.TrimSpace(project)
	if project == "" {
		return UncategorizedProject
	}
	return project
}

// Query groups persisted records by UTC date, project, and model. Blank
// project filters include every project; filtering by “未分类” also matches
// older records whose project field was not persisted.
func Query(records []usage_costs.Record, from, to, project string, now time.Time) (Result, error) {
	start, end, err := dateRange(from, to, now.UTC())
	if err != nil {
		return Result{}, err
	}
	project = strings.TrimSpace(project)
	result := Result{
		From: start.Format(dateLayout), To: end.Format(dateLayout), Project: project,
		Projects: []string{}, Daily: []Daily{},
	}
	projectNames := map[string]struct{}{UncategorizedProject: {}}
	groups := make(map[string]*aggregate)
	total := &aggregate{}
	for _, record := range records {
		name := NormalizeProject(record.Project)
		projectNames[name] = struct{}{}
		created, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil {
			continue
		}
		created = created.UTC()
		if created.Before(start) || created.After(end.AddDate(0, 0, 1).Add(-time.Nanosecond)) {
			continue
		}
		if project != "" && name != NormalizeProject(project) {
			continue
		}
		day := created.Format(dateLayout)
		key := day + "\x00" + name + "\x00" + record.Model
		if groups[key] == nil {
			groups[key] = &aggregate{date: day, project: name, model: record.Model}
		}
		groups[key].add(record)
		total.add(record)
	}
	for name := range projectNames {
		result.Projects = append(result.Projects, name)
	}
	sort.Strings(result.Projects)
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result.Daily = append(result.Daily, groups[key].daily())
	}
	result.Summary = total.summary()
	return result, nil
}

// NewHandler serves project usage from the gateway's persisted request log.
func NewHandler(store *usage_costs.Store) http.Handler {
	return &handler{store: store}
}

type handler struct {
	store *usage_costs.Store
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "仅支持 GET 请求", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/dashboard/api/project-usage" {
		http.NotFound(w, r)
		return
	}
	result, err := Query(h.store.Snapshot(), r.URL.Query().Get("from"), r.URL.Query().Get("to"), r.URL.Query().Get("project"), time.Now().UTC())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

type aggregate struct {
	date                 string
	project              string
	model                string
	requests             int
	totalTokens          int64
	totalTokensComplete  bool
	reportedRequests     int
	unknownTotalRequests int
	unreportedRequests   int
}

func (a *aggregate) add(record usage_costs.Record) {
	a.requests++
	usage := record.Usage
	if usage == nil || (usage.InputTokens == nil && usage.OutputTokens == nil && usage.CachedInputTokens == nil && usage.TotalTokens == nil) {
		a.unreportedRequests++
		a.totalTokensComplete = false
		return
	}
	a.reportedRequests++
	if usage.TotalTokens == nil {
		a.unknownTotalRequests++
		a.totalTokensComplete = false
		return
	}
	a.totalTokens += *usage.TotalTokens
	if a.requests == 1 {
		a.totalTokensComplete = true
	}
}

func (a *aggregate) daily() Daily {
	return Daily{
		Date: a.date, Project: a.project, Model: a.model, Requests: a.requests,
		TotalTokens:      intPointer(a.totalTokens, a.totalTokensComplete),
		ReportedRequests: a.reportedRequests, UnknownTotalRequests: a.unknownTotalRequests,
		UnreportedRequests: a.unreportedRequests,
	}
}

func (a *aggregate) summary() Summary {
	return Summary{
		Requests: a.requests, TotalTokens: intPointer(a.totalTokens, a.totalTokensComplete),
		ReportedRequests: a.reportedRequests, UnknownTotalRequests: a.unknownTotalRequests,
		UnreportedRequests: a.unreportedRequests,
	}
}

func dateRange(from, to string, now time.Time) (time.Time, time.Time, error) {
	end, err := parseDate(to)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if to == "" {
		end = dateAt(now)
	}
	start, err := parseDate(from)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if from == "" {
		start = end.AddDate(0, 0, -6)
	}
	if start.After(end) {
		return time.Time{}, time.Time{}, errors.New("from date must not be after to date")
	}
	return start, end, nil
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func dateAt(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func intPointer(value int64, known bool) *int64 {
	if !known {
		return nil
	}
	return &value
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
