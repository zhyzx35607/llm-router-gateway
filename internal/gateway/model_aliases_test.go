package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	modelaliases "github.com/zhyzx35607/llm-router-gateway/gateway/model_aliases"
)

func TestEnabledModelAliasRoutesAndRecordsActualModel(t *testing.T) {
	const (
		friendlyName = "快速写作"
		configuredID = "writer"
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

	aliases := modelaliases.NewMemory()
	if err := aliases.Create(modelaliases.Alias{
		Name: friendlyName, Provider: "test-upstream", ModelAlias: configuredID, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	config := Config{
		Providers: []Provider{{
			Name: "test-upstream", BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{{Alias: configuredID, Model: actualID}},
		}},
		ModelAliasStore: aliases,
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(
		fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"请写一段开场白"}]}`, friendlyName),
	))
	if err != nil {
		t.Fatal(err)
	}
	responseBody, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(responseBody), actualID) {
		t.Fatalf("别名请求响应 = %d %s", response.StatusCode, responseBody)
	}
	if upstreamCalls.Load() != 1 {
		t.Fatalf("上游调用次数 = %d，期望 1", upstreamCalls.Load())
	}

	historyResponse, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer historyResponse.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 {
		t.Fatalf("调用历史 = %+v，期望记录一条", history.Requests)
	}
	record := history.Requests[0]
	if record.RequestedModel != friendlyName || record.UpstreamModel != actualID || record.StatusCode != http.StatusOK {
		t.Fatalf("调用历史未保留别名和实际模型：请求模型=%q 上游模型=%q 状态码=%d", record.RequestedModel, record.UpstreamModel, record.StatusCode)
	}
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
