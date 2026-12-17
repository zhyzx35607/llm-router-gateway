package usage_costs

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// WriteBreakdownCSV writes grouped client/model totals for the usage report.
func WriteBreakdownCSV(w io.Writer, rows []BreakdownRow) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"客户端", "客户端标识", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "平均延迟（毫秒）", "估算费用（USD）", "用量未知请求", "价格未配置请求"}); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, row := range rows {
		record := []string{
			row.ClientLabel,
			row.ClientID,
			row.Provider,
			row.Model,
			strconv.Itoa(row.Requests),
			intString(row.InputTokens),
			intString(row.OutputTokens),
			floatString(row.AverageLatencyMS),
			floatString(row.EstimatedCostUSD),
			strconv.Itoa(row.UnknownUsageRequests),
			strconv.Itoa(row.UnpricedRequests),
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush CSV: %w", err)
	}
	return nil
}

// WriteBreakdownRequestCSV writes selected requests with their pseudonymous
// client identity and cost estimate.
func WriteBreakdownRequestCSV(w io.Writer, rows []BreakdownRequest) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"请求 ID", "请求时间", "客户端", "客户端标识", "服务商", "模型", "状态", "HTTP 状态码", "延迟（毫秒）", "输入令牌", "输出令牌", "估算费用（USD）", "用量未知", "价格未配置"}); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, row := range rows {
		statusCode := ""
		if row.StatusCode > 0 {
			statusCode = strconv.Itoa(row.StatusCode)
		}
		unknownUsage := "否"
		if row.UnknownUsage {
			unknownUsage = "是"
		}
		unpriced := "否"
		if row.Unpriced {
			unpriced = "是"
		}
		record := []string{
			row.ID,
			row.CreatedAt,
			row.ClientLabel,
			row.ClientID,
			row.Provider,
			row.Model,
			row.Status,
			statusCode,
			intString(row.LatencyMS),
			intString(row.InputTokens),
			intString(row.OutputTokens),
			floatString(row.EstimatedCostUSD),
			unknownUsage,
			unpriced,
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush CSV: %w", err)
	}
	return nil
}

// WriteCSV writes a UTF-8 daily model bill. Empty cells preserve unavailable
// usage and costs instead of implying they are zero.
func WriteCSV(w io.Writer, rows []DailyModel) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"日期", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "已知费用小计（USD）", "用量未知请求", "价格未配置请求"}); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, row := range rows {
		record := []string{
			row.Date,
			row.Provider,
			row.Model,
			strconv.Itoa(row.Requests),
			intString(row.InputTokens),
			intString(row.OutputTokens),
			intString(row.CachedInputTokens),
			floatString(row.EstimatedCostUSD),
			floatString(row.KnownEstimatedCostUSD),
			strconv.Itoa(row.UnknownUsageRequests),
			strconv.Itoa(row.UnpricedRequests),
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush CSV: %w", err)
	}
	return nil
}

// WriteRequestCSV writes individual usage records with their current cost
// estimate. Empty usage and cost cells remain distinguishable from zero.
func WriteRequestCSV(w io.Writer, rows []RequestDetail) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"请求 ID", "请求时间", "服务商", "模型", "状态", "HTTP 状态码", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "用量未知", "价格未配置", "延迟（毫秒）", "总令牌"}); err != nil {
		return fmt.Errorf("write request CSV header: %w", err)
	}
	for _, row := range rows {
		statusCode := ""
		if row.StatusCode > 0 {
			statusCode = strconv.Itoa(row.StatusCode)
		}
		unknownUsage := "否"
		if row.UnknownUsage {
			unknownUsage = "是"
		}
		unpriced := "否"
		if row.Unpriced {
			unpriced = "是"
		}
		var inputTokens, outputTokens, cachedInputTokens, totalTokens *int64
		if row.Usage != nil {
			inputTokens = row.Usage.InputTokens
			outputTokens = row.Usage.OutputTokens
			cachedInputTokens = row.Usage.CachedInputTokens
			totalTokens = row.Usage.TotalTokens
		}
		record := []string{
			row.ID,
			row.CreatedAt,
			row.Provider,
			row.Model,
			row.Status,
			statusCode,
			intString(inputTokens),
			intString(outputTokens),
			intString(cachedInputTokens),
			floatString(row.EstimatedCostUSD),
			unknownUsage,
			unpriced,
			intString(row.LatencyMS),
			intString(totalTokens),
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write request CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush request CSV: %w", err)
	}
	return nil
}

// WriteKeyUsageCSV writes per-request key usage with pseudonymous identities
// and current estimated costs.
func WriteKeyUsageCSV(w io.Writer, rows []KeyUsageRecord) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"请求 ID", "时间", "密钥标签", "模型", "服务商", "状态", "HTTP 状态码", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "用量未知", "价格未配置"}); err != nil {
		return fmt.Errorf("write key-usage CSV header: %w", err)
	}
	for _, row := range rows {
		unknownUsage := "否"
		if row.UnknownUsage {
			unknownUsage = "是"
		}
		unpriced := "否"
		if row.Unpriced {
			unpriced = "是"
		}
		var inputTokens, outputTokens, cachedInputTokens *int64
		if row.Tokens != nil {
			inputTokens = row.Tokens.Input
			outputTokens = row.Tokens.Output
			cachedInputTokens = row.Tokens.CachedInput
		}
		record := []string{
			row.ID,
			row.Time,
			row.KeyLabel,
			row.Model,
			row.Provider,
			row.Status,
			strconv.Itoa(row.StatusCode),
			intString(inputTokens),
			intString(outputTokens),
			intString(cachedInputTokens),
			floatString(row.EstimatedCostUSD),
			unknownUsage,
			unpriced,
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write key-usage CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush key-usage CSV: %w", err)
	}
	return nil
}

func intString(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func floatString(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}
