package key_usage

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// WriteCSV exports request details without including an API key's raw value.
func WriteCSV(w io.Writer, records []Record) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"请求 ID", "时间（UTC）", "密钥 ID", "模型", "服务商", "状态码", "输入令牌", "输出令牌", "总令牌"}); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, record := range records {
		row := []string{
			record.ID,
			record.CreatedAt,
			record.KeyID,
			record.Model,
			record.Provider,
			strconv.Itoa(record.StatusCode),
			intString(record.InputTokens),
			intString(record.OutputTokens),
			intString(record.TotalTokens),
		}
		if err := writer.Write(row); err != nil {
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
