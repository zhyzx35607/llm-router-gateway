package usage_costs

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// WriteCSV writes a UTF-8 daily model bill. Empty cells preserve unavailable
// usage and costs instead of implying they are zero.
func WriteCSV(w io.Writer, rows []DailyModel) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"日期", "服务商", "模型", "币种", "请求数", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用", "用量未知请求", "价格未配置请求"}); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, row := range rows {
		record := []string{
			row.Date,
			row.Provider,
			row.Model,
			row.Currency,
			strconv.Itoa(row.Requests),
			intString(row.InputTokens),
			intString(row.OutputTokens),
			intString(row.CachedInputTokens),
			floatString(row.EstimatedCost),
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
