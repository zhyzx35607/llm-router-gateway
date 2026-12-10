package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	modelaliases "github.com/zhyzx35607/llm-router-gateway/gateway/model_aliases"
)

func TestModelAliasAPIConfiguresRoutesAndRecordsActualModel(t *testing.T) {
	const (
		friendlyName = "快速写作"
		configuredID = "editor"
		actualID     = "vendor/writing-model-2026"
	)
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("解析上游请求失败：%v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		upstreamCalls.Add(1)
		if input.Model != actualID {
			t.Errorf("上游模型 ID = %q，期望 %q", input.Model, actualID)
		}
		writeTestCompletion(w, input.Model)
	}))
	defer upstream.Close()

	config := Config{
		Providers: []Provider{{
			Name: "test-upstream", BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{
				{Alias: "writer", Model: "vendor/old-writing-model"},
				{Alias: configuredID, Model: actualID},
			},
		}},
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	status, body := requestJSON(t, http.DefaultClient, http.MethodGet, server.URL+"/dashboard/api/model-aliases", nil)
	if status != http.StatusOK {
		t.Fatalf("读取模型别名配置 = %d %s", status, body)
	}
	var listing struct {
		Models []struct {
			Alias         string `json:"alias"`
			Provider      string `json:"provider"`
			UpstreamModel string `json:"upstream_model"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &listing); err != nil {
		t.Fatal(err)
	}
	if len(listing.Models) != 2 || listing.Models[1].Alias != configuredID || listing.Models[1].Provider != "test-upstream" || listing.Models[1].UpstreamModel != actualID {
		t.Fatalf("下拉模型列表 = %+v", listing.Models)
	}

	invalid := modelaliases.Alias{Name: friendlyName, Provider: "test-upstream", ModelAlias: "missing", Enabled: true}
	status, body = requestJSON(t, http.DefaultClient, http.MethodPost, server.URL+"/dashboard/api/model-aliases", invalid)
	if status != http.StatusBadRequest {
		t.Fatalf("接受了未配置的模型映射：%d %s", status, body)
	}

	created := modelaliases.Alias{Name: friendlyName, Provider: "test-upstream", ModelAlias: "writer", Enabled: true}
	status, body = requestJSON(t, http.DefaultClient, http.MethodPost, server.URL+"/dashboard/api/model-aliases", created)
	if status != http.StatusCreated {
		t.Fatalf("新增模型别名 = %d %s", status, body)
	}
	var saved modelaliases.Alias
	if err := json.Unmarshal(body, &saved); err != nil || saved.Name != friendlyName || !saved.Enabled {
		t.Fatalf("新增响应别名 = %+v, err=%v", saved, err)
	}

	updated := modelaliases.Alias{Name: friendlyName, Provider: "test-upstream", ModelAlias: configuredID, Enabled: true}
	status, body = requestJSON(t, http.DefaultClient, http.MethodPut, server.URL+"/dashboard/api/model-aliases/"+url.PathEscape(friendlyName), updated)
	if status != http.StatusOK {
		t.Fatalf("修改模型映射 = %d %s", status, body)
	}
	if err := json.Unmarshal(body, &saved); err != nil || saved.ModelAlias != configuredID {
		t.Fatalf("修改响应映射 = %+v, err=%v", saved, err)
	}

	status, body = requestJSON(t, http.DefaultClient, http.MethodPost, server.URL+"/v1/chat/completions", map[string]any{
		"model": friendlyName, "messages": []map[string]string{{"role": "user", "content": "请写一段开场白"}},
	})
	if status != http.StatusOK || !strings.Contains(string(body), actualID) {
		t.Fatalf("别名请求响应 = %d %s", status, body)
	}
	if upstreamCalls.Load() != 1 {
		t.Fatalf("上游调用次数 = %d，期望 1", upstreamCalls.Load())
	}

	status, body = requestJSON(t, http.DefaultClient, http.MethodGet, server.URL+"/api/requests", nil)
	if status != http.StatusOK {
		t.Fatalf("读取调用历史 = %d %s", status, body)
	}
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.Unmarshal(body, &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 {
		t.Fatalf("调用历史 = %+v，期望记录一条", history.Requests)
	}
	record := history.Requests[0]
	if record.RequestedModel != friendlyName || record.UpstreamModel != actualID || record.StatusCode != http.StatusOK {
		t.Fatalf("调用历史未保留别名和实际模型：请求模型=%q 上游模型=%q 状态码=%d", record.RequestedModel, record.UpstreamModel, record.StatusCode)
	}

	updated.Enabled = false
	status, body = requestJSON(t, http.DefaultClient, http.MethodPut, server.URL+"/dashboard/api/model-aliases/"+url.PathEscape(friendlyName), updated)
	if status != http.StatusOK {
		t.Fatalf("停用模型别名 = %d %s", status, body)
	}
	if err := json.Unmarshal(body, &saved); err != nil || saved.Enabled {
		t.Fatalf("停用响应 = %+v, err=%v", saved, err)
	}
	status, body = requestJSON(t, http.DefaultClient, http.MethodPost, server.URL+"/v1/chat/completions", map[string]any{
		"model": friendlyName, "messages": []map[string]string{{"role": "user", "content": "try disabled alias"}},
	})
	if status == http.StatusOK || upstreamCalls.Load() != 1 {
		t.Fatalf("停用别名仍可调用：状态码=%d 上游调用次数=%d，响应=%s", status, upstreamCalls.Load(), body)
	}

	status, body = requestJSON(t, http.DefaultClient, http.MethodDelete, server.URL+"/dashboard/api/model-aliases/"+url.PathEscape(friendlyName), nil)
	if status != http.StatusNoContent {
		t.Fatalf("删除模型别名 = %d %s", status, body)
	}
}

func requestJSON(t *testing.T, client *http.Client, method, endpoint string, value any) (int, []byte) {
	t.Helper()
	var requestBody io.Reader
	if value != nil {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		requestBody = strings.NewReader(string(encoded))
	}
	request, err := http.NewRequest(method, endpoint, requestBody)
	if err != nil {
		t.Fatal(err)
	}
	if value != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, body
}

func TestDisabledModelAliasCannotRoute(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		writeTestCompletion(w, "unexpected")
	}))
	defer upstream.Close()

	aliases := modelaliases.NewMemory()
	if err := aliases.Create(modelaliases.Alias{
		Name: "便宜翻译", Provider: "test-upstream", ModelAlias: "translator", Enabled: false,
	}); err != nil {
		t.Fatal(err)
	}
	config := Config{
		Providers: []Provider{{
			Name: "test-upstream", BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{{Alias: "translator", Model: "vendor/translation-model"}},
		}},
		ModelAliasStore: aliases,
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(
		`{"model":"便宜翻译","messages":[{"role":"user","content":"translate"}]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode == http.StatusOK || upstreamCalls.Load() != 0 {
		t.Fatalf("停用别名仍可调用：状态码=%d 上游调用次数=%d", response.StatusCode, upstreamCalls.Load())
	}
}
