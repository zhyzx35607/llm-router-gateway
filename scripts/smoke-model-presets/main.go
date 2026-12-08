// Command smoke-model-presets exercises a saved model preset through the
// dashboard API and a live OpenAI-compatible provider.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	internalgateway "github.com/zhyzx35607/llm-router-gateway/internal/gateway"
	"gopkg.in/yaml.v3"
)

type gatewayConfig struct {
	Server struct {
		Address string `yaml:"address"`
	} `yaml:"server"`
	Providers    []providerConfig `yaml:"providers"`
	ModelPresets string           `yaml:"model_presets"`
}

type providerConfig struct {
	Name    string        `yaml:"name"`
	BaseURL string        `yaml:"base_url"`
	APIKey  string        `yaml:"api_key"`
	Models  []modelConfig `yaml:"models"`
}

type modelConfig struct {
	Alias string `yaml:"alias"`
	Model string `yaml:"model"`
}

type preset struct {
	Name          string  `json:"name"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	UpstreamModel string  `json:"upstream_model"`
	Temperature   float64 `json:"temperature"`
	MaxTokens     int     `json:"max_tokens"`
	SystemPrompt  string  `json:"system_prompt"`
}

type requestRecord struct {
	RequestedModel string `json:"requested_model"`
	Model          string `json:"model"`
	Provider       string `json:"provider"`
	Upstream       string `json:"upstream"`
	UpstreamModel  string `json:"upstream_model"`
	StatusCode     int    `json:"status_code"`
}

type presetList struct {
	Presets []preset `json:"presets"`
}

type presetExport struct {
	Version int                 `json:"version"`
	Presets []presetExportEntry `json:"presets"`
}

type presetExportEntry struct {
	Name         string  `json:"name"`
	Provider     string  `json:"provider"`
	Model        string  `json:"model"`
	Temperature  float64 `json:"temperature"`
	MaxTokens    int     `json:"max_tokens"`
	SystemPrompt string  `json:"system_prompt,omitempty"`
}

type persistedPreset struct {
	Name            string  `json:"name"`
	Provider        string  `json:"provider"`
	ModelAlias      string  `json:"model_alias"`
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"max_output_tokens"`
	SystemPrompt    string  `json:"system_prompt"`
}

type persistedPresetFile struct {
	Presets []persistedPreset `json:"presets"`
}

type upstreamChatRequest struct {
	Model       string        `json:"model"`
	Temperature *float64      `json:"temperature"`
	MaxTokens   *int          `json:"max_tokens"`
	Messages    []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type localProvider struct {
	name     string
	model    string
	mu       sync.Mutex
	requests []upstreamChatRequest
}

func main() {
	launch := flag.Bool("launch", false, "启动隔离网关并调用已配置的真实服务商")
	liveProvider := flag.Bool("live-provider", false, "向已配置的真实服务商发送请求")
	localProvider := flag.Bool("local-provider", false, "使用内置本地服务商验证两个模型预设，无需 API 密钥")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "用法：")
		fmt.Fprintln(os.Stderr, "  go run ./scripts/smoke-model-presets --local-provider")
		fmt.Fprintln(os.Stderr, "  MODEL_PRESETS_API_KEY=密钥 go run ./scripts/smoke-model-presets --launch --live-provider")
		fmt.Fprintln(os.Stderr, "选项：")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 || (*localProvider && (*launch || *liveProvider)) || (!*localProvider && (!*launch || !*liveProvider)) {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if *localProvider {
		err = runLocal()
	} else {
		err = run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "模型预设冒烟验证失败：", err)
		os.Exit(1)
	}
}

func run() error {
	apiKey := firstNonEmpty(os.Getenv("MODEL_PRESETS_API_KEY"), os.Getenv("OPENAI_API_KEY"))
	if apiKey == "" {
		return errors.New("set MODEL_PRESETS_API_KEY or OPENAI_API_KEY for the live provider")
	}
	baseURL := firstNonEmpty(os.Getenv("MODEL_PRESETS_BASE_URL"), os.Getenv("OPENAI_BASE_URL"), "https://api.openai.com/v1")
	parsedBase, err := url.Parse(baseURL)
	if err != nil || (parsedBase.Scheme != "http" && parsedBase.Scheme != "https") || parsedBase.Host == "" || parsedBase.User != nil {
		return errors.New("MODEL_PRESETS_BASE_URL must be a valid HTTP(S) provider URL without embedded credentials")
	}
	modelID := strings.TrimSpace(os.Getenv("MODEL_PRESETS_MODEL"))
	if modelID == "" {
		modelID = discoverModel(baseURL, apiKey)
	}

	root, err := findRoot()
	if err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("enter repository: %w", err)
	}
	tmpDir, err := os.MkdirTemp(root, ".smoke-model-presets-")
	if err != nil {
		return fmt.Errorf("create temporary smoke directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("choose local port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	config := gatewayConfig{ModelPresets: "model-presets.json"}
	config.Server.Address = fmt.Sprintf("127.0.0.1:%d", port)
	config.Providers = []providerConfig{{
		Name: "live-provider", BaseURL: baseURL, APIKey: "${MODEL_PRESETS_SMOKE_KEY}",
		Models: []modelConfig{{Alias: "live-model", Model: modelID}},
	}}
	configData, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode temporary gateway config: %w", err)
	}
	configPath := filepath.Join(tmpDir, "gateway.yaml")
	if err := os.WriteFile(configPath, configData, 0600); err != nil {
		return fmt.Errorf("write temporary gateway config: %w", err)
	}

	binaryPath := filepath.Join(tmpDir, "llm-router")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/llm-router")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build gateway: %w\n%s", err, strings.TrimSpace(string(output)))
	}

	var logs bytes.Buffer
	server := exec.Command(binaryPath, "--config", configPath)
	server.Dir = root
	server.Env = withoutEnv(os.Environ(), "MODEL_PRESETS_SMOKE_KEY")
	server.Env = append(server.Env, "MODEL_PRESETS_SMOKE_KEY="+apiKey)
	server.Stdout = &logs
	server.Stderr = &logs
	if err := server.Start(); err != nil {
		return fmt.Errorf("start gateway: %w", err)
	}
	done := make(chan struct{})
	var processErr error
	go func() {
		processErr = server.Wait()
		close(done)
	}()
	defer func() {
		select {
		case <-done:
		default:
			_ = server.Process.Kill()
			<-done
		}
	}()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 2 * time.Minute}
	if err := waitReady(client, base+"/v1/models", done, &processErr, &logs); err != nil {
		return err
	}

	name := fmt.Sprintf("smoke-%d", time.Now().UnixNano())
	created, err := requestJSON[preset](client, http.MethodPost, base+"/dashboard/api/model-presets", map[string]any{
		"name": name, "provider": "live-provider", "model": "live-model", "temperature": 0.2, "max_tokens": 16,
	})
	if err != nil {
		return fmt.Errorf("create preset through dashboard API: %w", err)
	}
	if created.Name != name || created.Provider != "live-provider" || created.UpstreamModel != modelID {
		return fmt.Errorf("dashboard resolved preset unexpectedly: name=%q provider=%q upstream_model=%q", created.Name, created.Provider, created.UpstreamModel)
	}

	completion, err := requestJSON[struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}](client, http.MethodPost, base+"/v1/chat/completions", map[string]any{
		"model": name, "messages": []map[string]string{{"role": "user", "content": "Reply with the single word ready."}},
	})
	if err != nil {
		return fmt.Errorf("send live completion using preset name: %w", err)
	}
	if len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		return errors.New("live provider returned no completion content")
	}
	if completion.Model != "" && completion.Model != modelID {
		return fmt.Errorf("provider response model %q does not match resolved upstream model %q", completion.Model, modelID)
	}

	requests, err := requestJSON[struct {
		Requests []requestRecord `json:"requests"`
	}](client, http.MethodGet, base+"/api/requests?range=all", nil)
	if err != nil {
		return fmt.Errorf("read gateway request record: %w", err)
	}
	var found *requestRecord
	for i := range requests.Requests {
		if requests.Requests[i].RequestedModel == name {
			found = &requests.Requests[i]
			break
		}
	}
	expectedUpstream := fmt.Sprintf("live-provider (%s%s)", parsedBase.Host, strings.TrimRight(parsedBase.Path, "/"))
	if found == nil || found.Provider != "live-provider" || found.Model != "live-model" || found.UpstreamModel != modelID || found.Upstream != expectedUpstream || found.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway did not record the expected resolved request: %#v", found)
	}

	fmt.Printf("Live completion succeeded with preset %q; dashboard resolved it to %s/%s, and the gateway recorded provider %s.\n", name, created.Provider, created.UpstreamModel, found.Provider)
	return nil
}

func runLocal() error {
	if err := checkDashboardEntryAndEmptyModelState(); err != nil {
		return err
	}

	root, err := findRoot()
	if err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("进入仓库目录：%w", err)
	}
	tmpDir, err := os.MkdirTemp(root, ".smoke-model-presets-local-")
	if err != nil {
		return fmt.Errorf("创建临时验证目录：%w", err)
	}
	defer os.RemoveAll(tmpDir)

	providerA, serverA := newLocalProvider("本地服务商甲", "demo-fast-model")
	defer serverA.Close()
	providerB, serverB := newLocalProvider("本地服务商乙", "demo-careful-model")
	defer serverB.Close()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("选择本地网关端口：%w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	config := gatewayConfig{ModelPresets: "model-presets.json"}
	config.Server.Address = fmt.Sprintf("127.0.0.1:%d", port)
	config.Providers = []providerConfig{
		{Name: "provider-a", BaseURL: serverA.URL + "/v1", Models: []modelConfig{{Alias: "fast", Model: providerA.model}}},
		{Name: "provider-b", BaseURL: serverB.URL + "/v1", Models: []modelConfig{{Alias: "careful", Model: providerB.model}}},
	}
	configData, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("编码临时网关配置：%w", err)
	}
	configPath := filepath.Join(tmpDir, "gateway.yaml")
	if err := os.WriteFile(configPath, configData, 0600); err != nil {
		return fmt.Errorf("写入临时网关配置：%w", err)
	}

	binaryPath := filepath.Join(tmpDir, "llm-router")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/llm-router")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("构建网关：%w\n%s", err, strings.TrimSpace(string(output)))
	}

	var logs bytes.Buffer
	server := exec.Command(binaryPath, "--config", configPath)
	server.Dir = root
	server.Env = withoutEnv(os.Environ(), "MODEL_PRESETS_SMOKE_KEY")
	server.Stdout = &logs
	server.Stderr = &logs
	if err := server.Start(); err != nil {
		return fmt.Errorf("启动网关：%w", err)
	}
	done := make(chan struct{})
	var processErr error
	go func() {
		processErr = server.Wait()
		close(done)
	}()
	defer func() {
		select {
		case <-done:
		default:
			_ = server.Process.Kill()
			<-done
		}
	}()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 15 * time.Second}
	if err := waitReady(client, base+"/v1/models", done, &processErr, &logs); err != nil {
		return err
	}

	want := []preset{
		{Name: "fast-writing", Provider: "provider-a", Model: "fast", UpstreamModel: providerA.model, Temperature: 0.2, MaxTokens: 128, SystemPrompt: "用简洁中文回答。"},
		{Name: "careful-code", Provider: "provider-b", Model: "careful", UpstreamModel: providerB.model, Temperature: 0.8, MaxTokens: 768, SystemPrompt: "先分析，再给出可验证的代码。"},
	}
	for _, item := range want {
		created, err := requestJSON[preset](client, http.MethodPost, base+"/dashboard/api/model-presets", map[string]any{
			"name": item.Name, "provider": item.Provider, "model": item.Model,
			"temperature": item.Temperature, "max_tokens": item.MaxTokens, "system_prompt": item.SystemPrompt,
		})
		if err != nil {
			return fmt.Errorf("通过仪表盘 API 创建预设 %q：%w", item.Name, err)
		}
		if !samePreset(created, item) {
			return fmt.Errorf("仪表盘 API 返回的预设 %q 不匹配：%+v", item.Name, created)
		}
	}

	want[0].Temperature = 0.35
	want[0].MaxTokens = 160
	want[0].SystemPrompt = "用简洁中文回答，并给出一个例子。"
	updated, err := requestJSON[preset](client, http.MethodPut, base+"/dashboard/api/model-presets/"+url.PathEscape(want[0].Name), map[string]any{
		"name": want[0].Name, "provider": want[0].Provider, "model": want[0].Model,
		"temperature": want[0].Temperature, "max_tokens": want[0].MaxTokens, "system_prompt": want[0].SystemPrompt,
	})
	if err != nil {
		return fmt.Errorf("通过仪表盘 API 编辑预设：%w", err)
	}
	if !samePreset(updated, want[0]) {
		return fmt.Errorf("编辑后的预设不匹配：%+v", updated)
	}

	duplicate := want[1]
	duplicate.Name = "careful-code-copy"
	duplicated, err := requestJSON[preset](client, http.MethodPost, base+"/dashboard/api/model-presets/"+url.PathEscape(want[1].Name)+"/duplicate", map[string]string{"name": duplicate.Name})
	if err != nil {
		return fmt.Errorf("通过仪表盘 API 复制预设：%w", err)
	}
	if !samePreset(duplicated, duplicate) {
		return fmt.Errorf("复制后的预设不匹配：%+v", duplicated)
	}
	if err := requestNoContent(client, http.MethodDelete, base+"/dashboard/api/model-presets/"+url.PathEscape(duplicate.Name)); err != nil {
		return fmt.Errorf("通过仪表盘 API 删除复制预设：%w", err)
	}

	listed, err := requestJSON[presetList](client, http.MethodGet, base+"/dashboard/api/model-presets", nil)
	if err != nil {
		return fmt.Errorf("通过仪表盘 API 列出预设：%w", err)
	}
	if len(listed.Presets) != len(want) {
		return fmt.Errorf("预设列表数量不匹配：得到 %d 个，期望 %d 个", len(listed.Presets), len(want))
	}
	for _, expected := range want {
		var found bool
		for _, actual := range listed.Presets {
			if actual.Name == expected.Name {
				found = samePreset(actual, expected)
				break
			}
		}
		if !found {
			return fmt.Errorf("仪表盘预设列表中缺少或错误的预设 %q", expected.Name)
		}
	}

	persistedData, err := os.ReadFile(filepath.Join(tmpDir, "model-presets.json"))
	if err != nil {
		return fmt.Errorf("读取网关持久化预设文件：%w", err)
	}
	var persisted persistedPresetFile
	if err := json.Unmarshal(persistedData, &persisted); err != nil {
		return fmt.Errorf("解析网关持久化预设文件：%w", err)
	}
	if len(persisted.Presets) != len(want) {
		return fmt.Errorf("网关持久化预设数量不匹配：得到 %d 个，期望 %d 个", len(persisted.Presets), len(want))
	}
	for _, expected := range want {
		var found bool
		for _, actual := range persisted.Presets {
			if actual.Name == expected.Name && actual.Provider == expected.Provider && actual.ModelAlias == expected.Model && actual.Temperature == expected.Temperature && actual.MaxOutputTokens == expected.MaxTokens && actual.SystemPrompt == expected.SystemPrompt {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("网关持久化文件中缺少或错误的预设 %q", expected.Name)
		}
	}

	// Dashboard export is client-side: verify the downloadable JSON contract
	// using the same API list that the page exports.
	exported := presetExport{Version: 1, Presets: make([]presetExportEntry, 0, len(listed.Presets))}
	for _, item := range listed.Presets {
		exported.Presets = append(exported.Presets, presetExportEntry{
			Name: item.Name, Provider: item.Provider, Model: item.Model,
			Temperature: item.Temperature, MaxTokens: item.MaxTokens, SystemPrompt: item.SystemPrompt,
		})
	}
	exportData, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return fmt.Errorf("编码预设 JSON 导出：%w", err)
	}
	exportPath := filepath.Join(tmpDir, "download-model-presets.json")
	if err := os.WriteFile(exportPath, exportData, 0600); err != nil {
		return fmt.Errorf("写入预设 JSON 导出：%w", err)
	}
	exportData, err = os.ReadFile(exportPath)
	if err != nil {
		return fmt.Errorf("回读预设 JSON 导出文件：%w", err)
	}
	var verifiedExport presetExport
	if err := json.Unmarshal(exportData, &verifiedExport); err != nil {
		return fmt.Errorf("读取预设 JSON 导出：%w", err)
	}
	if verifiedExport.Version != 1 || len(verifiedExport.Presets) != len(want) {
		return fmt.Errorf("预设 JSON 导出内容不匹配：版本 %d，条目数 %d", verifiedExport.Version, len(verifiedExport.Presets))
	}
	for _, expected := range want {
		var found bool
		for _, actual := range verifiedExport.Presets {
			if actual.Name == expected.Name && actual.Provider == expected.Provider && actual.Model == expected.Model && actual.Temperature == expected.Temperature && actual.MaxTokens == expected.MaxTokens && actual.SystemPrompt == expected.SystemPrompt {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("预设 JSON 导出中缺少或错误的预设 %q", expected.Name)
		}
	}

	// Simulate importing the downloaded file into a fresh Playground state.
	// Keep one name present with changed values to exercise PUT, and remove
	// the other to exercise POST, matching the page's case-insensitive lookup.
	changedPreset := want[0]
	changedPreset.Temperature = 0.9
	changedPreset.MaxTokens = 32
	changedPreset.SystemPrompt = "临时修改"
	if _, err := requestJSON[preset](client, http.MethodPut, base+"/dashboard/api/model-presets/"+url.PathEscape(changedPreset.Name), map[string]any{
		"name": changedPreset.Name, "provider": changedPreset.Provider, "model": changedPreset.Model,
		"temperature": changedPreset.Temperature, "max_tokens": changedPreset.MaxTokens, "system_prompt": changedPreset.SystemPrompt,
	}); err != nil {
		return fmt.Errorf("准备预设 JSON 导入更新路径：%w", err)
	}
	if err := requestNoContent(client, http.MethodDelete, base+"/dashboard/api/model-presets/"+url.PathEscape(want[1].Name)); err != nil {
		return fmt.Errorf("准备预设 JSON 导入新建路径：%w", err)
	}
	beforeImport, err := requestJSON[presetList](client, http.MethodGet, base+"/dashboard/api/model-presets", nil)
	if err != nil {
		return fmt.Errorf("读取导入前的预设列表：%w", err)
	}
	createdOnImport, updatedOnImport := 0, 0
	for _, entry := range verifiedExport.Presets {
		method, endpoint := http.MethodPost, base+"/dashboard/api/model-presets"
		for _, existing := range beforeImport.Presets {
			if strings.EqualFold(existing.Name, entry.Name) {
				method = http.MethodPut
				endpoint += "/" + url.PathEscape(existing.Name)
				break
			}
		}
		imported, err := requestJSON[preset](client, method, endpoint, map[string]any{
			"name": entry.Name, "provider": entry.Provider, "model": entry.Model,
			"temperature": entry.Temperature, "max_tokens": entry.MaxTokens, "system_prompt": entry.SystemPrompt,
		})
		if err != nil {
			return fmt.Errorf("通过 JSON 导入 API %s 预设 %q：%w", method, entry.Name, err)
		}
		if method == http.MethodPost {
			createdOnImport++
		} else {
			updatedOnImport++
		}
		var expected preset
		for _, item := range want {
			if item.Name == entry.Name {
				expected = item
				break
			}
		}
		if !samePreset(imported, expected) {
			return fmt.Errorf("JSON 导入恢复的预设 %q 不匹配：%+v", entry.Name, imported)
		}
	}
	if createdOnImport != 1 || updatedOnImport != 1 {
		return fmt.Errorf("JSON 导入未覆盖新建和更新路径：POST %d 次，PUT %d 次", createdOnImport, updatedOnImport)
	}
	restored, err := requestJSON[presetList](client, http.MethodGet, base+"/dashboard/api/model-presets", nil)
	if err != nil {
		return fmt.Errorf("读取 JSON 导入后的预设列表：%w", err)
	}
	if len(restored.Presets) != len(want) {
		return fmt.Errorf("JSON 导入后的预设数量不匹配：得到 %d 个，期望 %d 个", len(restored.Presets), len(want))
	}
	for _, expected := range want {
		var found bool
		for _, actual := range restored.Presets {
			if actual.Name == expected.Name {
				found = samePreset(actual, expected)
				break
			}
		}
		if !found {
			return fmt.Errorf("JSON 导入后缺少或错误的预设 %q", expected.Name)
		}
	}

	for _, item := range want {
		completion, err := requestJSON[struct {
			Choices []struct {
				Message chatMessage `json:"message"`
			} `json:"choices"`
		}](client, http.MethodPost, base+"/v1/chat/completions", map[string]any{
			"model":    item.Name,
			"messages": []chatMessage{{Role: "user", Content: "请用一句话回答。"}},
		})
		if err != nil {
			return fmt.Errorf("使用预设 %q 发送网关请求：%w", item.Name, err)
		}
		if len(completion.Choices) != 1 || completion.Choices[0].Message.Content == "" {
			return fmt.Errorf("预设 %q 未得到有效响应", item.Name)
		}
	}

	if err := assertProviderRequest(providerA, want[0]); err != nil {
		return err
	}
	if err := assertProviderRequest(providerB, want[1]); err != nil {
		return err
	}
	fmt.Println("本地模型预设冒烟验证通过：已检查仪表盘和无模型提示，创建、编辑、复制并删除预设，完成 JSON 导出和导入，并确认请求按预设切换服务商、模型、温度、最大输出长度和系统提示。")
	return nil
}

func checkDashboardEntryAndEmptyModelState() error {
	server := httptest.NewServer(internalgateway.New(internalgateway.Config{}))
	defer server.Close()
	client := server.Client()

	pages := []struct {
		path     string
		contains []string
	}{
		{path: "/", contains: []string{`href="#model-presets"`, `id="model-presets"`, `lang="zh-CN"`, "尚未配置可用模型。请先在网关配置中添加服务商和模型，再创建预设。"}},
		{path: "/dashboard.js", contains: []string{"presetNoModelsMessage.hidden = providers.length > 0;", "if (!providers.length)", "presetProviderSelect.disabled = true;", "presetModelSelect.disabled = true;", "presetSaveButton.disabled = true;"}},
		{path: "/stream-playground/", contains: []string{`id="preset-select"`, `id="export-presets"`, `id="import-presets-button"`, `id="import-presets-file"`}},
		{path: "/stream-playground/app.js", contains: []string{"function exportPresets()", "function importPresets(file)", "item.name.toLowerCase() === preset.name.toLowerCase()", "method: existing ? 'PUT' : 'POST'"}},
	}
	for _, page := range pages {
		response, err := client.Get(server.URL + page.path)
		if err != nil {
			return fmt.Errorf("获取页面 %s：%w", page.path, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		_ = response.Body.Close()
		if readErr != nil {
			return fmt.Errorf("读取页面 %s：%w", page.path, readErr)
		}
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("页面 %s 返回 HTTP %d", page.path, response.StatusCode)
		}
		for _, fragment := range page.contains {
			if !strings.Contains(string(data), fragment) {
				return fmt.Errorf("页面 %s 缺少预期内容 %q", page.path, fragment)
			}
		}
	}

	models, err := requestJSON[struct {
		Models []json.RawMessage `json:"models"`
	}](client, http.MethodGet, server.URL+"/dashboard/api/model-presets/models", nil)
	if err != nil {
		return fmt.Errorf("检查无模型预设接口：%w", err)
	}
	if len(models.Models) != 0 {
		return fmt.Errorf("空配置预设接口返回了 %d 个模型", len(models.Models))
	}
	return nil
}

func newLocalProvider(name, model string) (*localProvider, *httptest.Server) {
	provider := &localProvider{name: name, model: model}
	server := httptest.NewServer(http.HandlerFunc(provider.serveHTTP))
	return provider, server
}

func (p *localProvider) serveHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v1/models":
		writeJSONResponse(w, map[string]any{"object": "list", "data": []map[string]string{{"id": p.model, "object": "model"}}})
	case "/v1/chat/completions":
		var input upstreamChatRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		p.requests = append(p.requests, input)
		p.mu.Unlock()
		writeJSONResponse(w, map[string]any{
			"id": "local-model-preset-smoke", "object": "chat.completion", "model": input.Model,
			"choices": []map[string]any{{"index": 0, "message": map[string]string{"role": "assistant", "content": "本地服务商已收到请求"}, "finish_reason": "stop"}},
			"usage":   map[string]int{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		})
	default:
		http.NotFound(w, r)
	}
}

func writeJSONResponse(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func samePreset(actual, expected preset) bool {
	return actual.Name == expected.Name && actual.Provider == expected.Provider && actual.Model == expected.Model &&
		actual.UpstreamModel == expected.UpstreamModel && actual.Temperature == expected.Temperature &&
		actual.MaxTokens == expected.MaxTokens && actual.SystemPrompt == expected.SystemPrompt
}

func assertProviderRequest(provider *localProvider, expected preset) error {
	provider.mu.Lock()
	requests := append([]upstreamChatRequest(nil), provider.requests...)
	provider.mu.Unlock()
	if len(requests) != 1 {
		return fmt.Errorf("%s 收到 %d 个请求，期望 1 个", provider.name, len(requests))
	}
	request := requests[0]
	if request.Model != expected.UpstreamModel || request.Temperature == nil || *request.Temperature != expected.Temperature || request.MaxTokens == nil || *request.MaxTokens != expected.MaxTokens {
		return fmt.Errorf("%s 收到的模型或生成参数不匹配：%+v", provider.name, request)
	}
	if len(request.Messages) != 2 || request.Messages[0].Role != "system" || request.Messages[0].Content != expected.SystemPrompt || request.Messages[1].Role != "user" {
		return fmt.Errorf("%s 收到的系统提示或消息顺序不匹配：%+v", provider.name, request.Messages)
	}
	return nil
}

func waitReady(client *http.Client, endpoint string, done <-chan struct{}, processErr *error, logs *bytes.Buffer) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			if *processErr != nil {
				return fmt.Errorf("gateway exited before becoming ready: %w\n%s", *processErr, strings.TrimSpace(logs.String()))
			}
			return fmt.Errorf("gateway exited before becoming ready: %s", strings.TrimSpace(logs.String()))
		default:
		}
		response, err := client.Get(endpoint)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("gateway did not become ready within 30 seconds")
}

func requestJSON[T any](client *http.Client, method, endpoint string, body any) (T, error) {
	var result T
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return result, err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, endpoint, reader)
	if err != nil {
		return result, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return result, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, fmt.Errorf("%s %s returned HTTP %d: %s", method, endpoint, response.StatusCode, strings.TrimSpace(string(data)))
	}
	if len(data) == 0 || len(data) >= 4<<20 {
		return result, errors.New("response was empty or exceeded 4 MiB")
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("decode response: %w", err)
	}
	return result, nil
}

func requestNoContent(client *http.Client, method, endpoint string) error {
	request, err := http.NewRequest(method, endpoint, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		return fmt.Errorf("%s %s returned HTTP %d: %s", method, endpoint, response.StatusCode, strings.TrimSpace(string(data)))
	}
	return nil
}

func findRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	_, source, _, ok := runtime.Caller(0)
	if ok {
		return filepath.Clean(filepath.Join(filepath.Dir(source), "../..")), nil
	}
	return "", errors.New("could not find repository root (go.mod)")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func withoutEnv(environment []string, key string) []string {
	prefix := key + "="
	filtered := make([]string, 0, len(environment)+1)
	for _, value := range environment {
		if !strings.HasPrefix(value, prefix) {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func discoverModel(baseURL, apiKey string) string {
	parsed, _ := url.Parse(baseURL)
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/models"
	request, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "gpt-4o-mini"
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	response, err := (&http.Client{Timeout: 8 * time.Second}).Do(request)
	if err != nil {
		return "gpt-4o-mini"
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "gpt-4o-mini"
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&result); err != nil {
		return "gpt-4o-mini"
	}
	first := ""
	for _, model := range result.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if first == "" {
			first = id
		}
		if id == "gpt-4o-mini" {
			return id
		}
	}
	if first != "" {
		return first
	}
	return "gpt-4o-mini"
}
