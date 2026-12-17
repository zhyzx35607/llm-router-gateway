package gateway

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"gopkg.in/yaml.v3"
)

// ReadUsageRecords reads request records selected by a gateway config without
// opening or initializing any other gateway stores.
func ReadUsageRecords(configPath string) ([]usage_costs.Record, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, errors.New("无法读取配置文件，请检查文件路径和读取权限")
	}
	var raw struct {
		UsageCosts string `yaml:"usage_costs"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, errors.New("无法解析配置文件，请检查 YAML 格式和 usage_costs 字段")
	}

	usageCostsPath := raw.UsageCosts
	if usageCostsPath == "" {
		usageCostsPath = "usage-costs.json"
	}
	if !filepath.IsAbs(usageCostsPath) {
		usageCostsPath = filepath.Join(filepath.Dir(configPath), usageCostsPath)
	}
	records, err := usage_costs.ReadRecords(usageCostsPath)
	if err != nil {
		return nil, errors.New("无法读取请求记录，请检查记录文件格式和读取权限")
	}
	return records, nil
}
