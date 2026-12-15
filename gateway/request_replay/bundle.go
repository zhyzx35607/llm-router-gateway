package request_replay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// BundleVersion is the version of the portable replay envelope.
	BundleVersion = 1
	// BundleKind identifies replay bundles and prevents an unrelated JSON file
	// from being accepted as a replay request.
	BundleKind = "llm-router-request-replay"
)

// Metadata identifies the route selected for a request. These values are
// aliases and provider names, never provider credentials.
type Metadata struct {
	Model          string `json:"model,omitempty"`
	RouterProfile  string `json:"router_profile,omitempty"`
	RouterProvider string `json:"router_provider,omitempty"`
}

// ResponseSummary is the portable, bounded portion of an upstream response.
// Content is capped at MaxResponseContentBytes when it is exported or
// imported.
type ResponseSummary struct {
	Status   int    `json:"status,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	Content  string `json:"content,omitempty"`
}

// Bundle is a versioned replay envelope. Request is always a sanitized JSON
// object when returned by ImportBundle or produced by ExportBundle.
type Bundle struct {
	Version         int             `json:"version"`
	Kind            string          `json:"kind"`
	CreatedAt       string          `json:"created_at"`
	Request         json.RawMessage `json:"request"`
	Metadata        Metadata        `json:"metadata"`
	Curl            string          `json:"curl"`
	ResponseSummary ResponseSummary `json:"response_summary"`
}

// ExportBundle sanitizes request and creates a portable replay bundle. The
// basic form leaves response details empty. Use ExportBundleWithDetails when
// a generated cURL command or an upstream response summary is available.
func ExportBundle(request json.RawMessage, metadata Metadata) ([]byte, error) {
	return ExportBundleWithDetails(request, metadata, "", ResponseSummary{})
}

// ExportBundleWithDetails is the detailed form of ExportBundle. Both curl and
// response are sanitized and bounded before they are written to the bundle.
func ExportBundleWithDetails(request json.RawMessage, metadata Metadata, curl string, response ResponseSummary) ([]byte, error) {
	if len(request) > MaxBundleBytes {
		return nil, bundleError("导出失败：请求内容超过 8 MB，请删减消息或参数后再试")
	}
	cleanRequest, err := SanitizeRequestJSON(request)
	if err != nil {
		return nil, err
	}
	metadata = normalizeMetadata(metadata)
	response = normalizeResponseSummary(response)
	cleanCurl := SanitizeCurl(curl)
	if len(cleanCurl) > MaxBundleBytes {
		return nil, bundleError("导出失败：cURL 内容超过 8 MB，请删减命令后再试")
	}

	bundle := Bundle{
		Version:         BundleVersion,
		Kind:            BundleKind,
		CreatedAt:       time.Now().UTC().Format(time.RFC3339Nano),
		Request:         json.RawMessage(cleanRequest),
		Metadata:        metadata,
		Curl:            cleanCurl,
		ResponseSummary: response,
	}
	encoded, err := json.Marshal(bundle)
	if err != nil {
		return nil, bundleError("导出失败：无法编码回放文件，请稍后重试")
	}
	if len(encoded) > MaxBundleBytes {
		return nil, bundleError("导出失败：回放文件超过 8 MB，请删减消息或响应摘要后再试")
	}
	return encoded, nil
}

// ImportBundle validates and sanitizes a replay bundle. A bundle containing a
// credential-bearing field is rejected with repair guidance. This makes it
// impossible for an import caller to accidentally restore a provider secret.
func ImportBundle(data []byte) (Bundle, error) {
	if len(data) > MaxBundleBytes {
		return Bundle{}, bundleError("导入失败：文件超过 8 MB，请导出较小的回放文件后再试")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var envelope map[string]json.RawMessage
	if err := decoder.Decode(&envelope); err != nil {
		return Bundle{}, bundleError("导入失败：JSON 格式无效，请重新导出回放文件")
	}
	if err := ensureEOF(decoder); err != nil {
		return Bundle{}, bundleError("导入失败：文件包含多段 JSON，请删除多余内容后再试")
	}
	if envelope == nil {
		return Bundle{}, bundleError("导入失败：文件必须是回放对象，请重新导出回放文件")
	}
	if err := validateEnvelopeKeys(envelope); err != nil {
		return Bundle{}, err
	}

	version, err := requiredInt(envelope, "version")
	if err != nil || version != BundleVersion {
		return Bundle{}, bundleError("导入失败：仅支持回放文件版本 1，请使用当前版本重新导出")
	}
	kind, err := requiredString(envelope, "kind")
	if err != nil || kind != BundleKind {
		return Bundle{}, bundleError("导入失败：文件类型不是请求回放包，请选择正确的 JSON 文件")
	}
	createdAt, err := requiredString(envelope, "created_at")
	if err != nil {
		return Bundle{}, bundleError("导入失败：缺少创建时间，请重新导出回放文件")
	}
	if _, err := time.Parse(time.RFC3339, createdAt); err != nil {
		return Bundle{}, bundleError("导入失败：创建时间格式无效，请重新导出回放文件")
	}

	requestRaw, ok := envelope["request"]
	if !ok || len(bytes.TrimSpace(requestRaw)) == 0 || bytes.Equal(bytes.TrimSpace(requestRaw), []byte("null")) {
		return Bundle{}, bundleError("导入失败：缺少请求对象，请重新导出回放文件")
	}
	if containsCredentialValue(requestRaw) {
		return Bundle{}, credentialImportError("请求")
	}
	cleanRequest, err := SanitizeRequestJSON(requestRaw)
	if err != nil {
		return Bundle{}, bundleError("导入失败：请求内容无效，请修正 JSON 后重新导出")
	}

	metadataRaw, ok := envelope["metadata"]
	if !ok || len(bytes.TrimSpace(metadataRaw)) == 0 || bytes.Equal(bytes.TrimSpace(metadataRaw), []byte("null")) {
		return Bundle{}, bundleError("导入失败：缺少路由元数据，请重新导出回放文件")
	}
	if containsCredentialValue(metadataRaw) {
		return Bundle{}, credentialImportError("路由元数据")
	}
	var metadata Metadata
	if err := json.Unmarshal(metadataRaw, &metadata); err != nil {
		return Bundle{}, bundleError("导入失败：路由元数据格式无效，请重新导出回放文件")
	}
	metadata = normalizeMetadata(metadata)

	curlRaw, ok := envelope["curl"]
	if !ok {
		return Bundle{}, bundleError("导入失败：缺少 cURL 字段，请重新导出回放文件")
	}
	if trimmedCurl := bytes.TrimSpace(curlRaw); len(trimmedCurl) == 0 || trimmedCurl[0] != '"' {
		return Bundle{}, bundleError("导入失败：cURL 字段格式无效，请重新导出回放文件")
	}
	var curl string
	if err := json.Unmarshal(curlRaw, &curl); err != nil {
		return Bundle{}, bundleError("导入失败：cURL 字段格式无效，请重新导出回放文件")
	}
	if cleanCurl := SanitizeCurl(curl); cleanCurl != curl {
		return Bundle{}, credentialImportError("cURL")
	}

	responseRaw, ok := envelope["response_summary"]
	if !ok || len(bytes.TrimSpace(responseRaw)) == 0 || bytes.Equal(bytes.TrimSpace(responseRaw), []byte("null")) {
		return Bundle{}, bundleError("导入失败：缺少响应摘要，请重新导出回放文件")
	}
	if containsCredentialValue(responseRaw) {
		return Bundle{}, credentialImportError("响应摘要")
	}
	var response ResponseSummary
	if err := json.Unmarshal(responseRaw, &response); err != nil {
		return Bundle{}, bundleError("导入失败：响应摘要格式无效，请重新导出回放文件")
	}
	response = normalizeResponseSummary(response)

	bundle := Bundle{
		Version:         version,
		Kind:            kind,
		CreatedAt:       createdAt,
		Request:         json.RawMessage(cleanRequest),
		Metadata:        metadata,
		Curl:            curl,
		ResponseSummary: response,
	}
	return bundle, nil
}

// ValidateBundle is a convenience alias for callers that only need to check
// an uploaded bundle while retaining the validated representation.
func ValidateBundle(data []byte) error {
	_, err := ImportBundle(data)
	return err
}

func normalizeMetadata(metadata Metadata) Metadata {
	metadata.Model = strings.TrimSpace(metadata.Model)
	metadata.RouterProfile = strings.TrimSpace(metadata.RouterProfile)
	metadata.RouterProvider = strings.TrimSpace(metadata.RouterProvider)
	return metadata
}

func normalizeResponseSummary(response ResponseSummary) ResponseSummary {
	response.Model = strings.TrimSpace(response.Model)
	response.Provider = strings.TrimSpace(response.Provider)
	response.Content = truncateUTF8(response.Content, MaxResponseContentBytes)
	return response
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	value = value[:maxBytes]
	for len(value) > 0 && !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func validateEnvelopeKeys(envelope map[string]json.RawMessage) error {
	allowed := map[string]struct{}{
		"version": {}, "kind": {}, "created_at": {}, "request": {},
		"metadata": {}, "curl": {}, "response_summary": {},
	}
	for key := range envelope {
		if _, ok := allowed[key]; !ok {
			return bundleError("导入失败：包含不支持的字段 %q，请删除该字段后再试", key)
		}
	}
	return nil
}

func requiredString(envelope map[string]json.RawMessage, key string) (string, error) {
	raw, ok := envelope[key]
	if !ok {
		return "", errors.New("missing")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || strings.TrimSpace(value) == "" {
		return "", errors.New("invalid")
	}
	return value, nil
}

func requiredInt(envelope map[string]json.RawMessage, key string) (int, error) {
	raw, ok := envelope[key]
	if !ok {
		return 0, errors.New("missing")
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, errors.New("invalid")
	}
	return value, nil
}

// containsCredentialValue checks the original representation before any
// sanitization. It catches nested object keys as well as URLs carrying query
// credentials or userinfo.
func containsCredentialValue(raw json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return true
	}
	return containsCredentialAny(value)
}

func containsCredentialAny(value any) bool {
	return containsCredentialAnyInContext(value, false)
}

func containsCredentialAnyInContext(value any, headerContext bool) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if SensitiveKey(key) || (headerContext && sensitiveHeaderKey(key)) {
				return true
			}
			if containsCredentialAnyInContext(child, headerContext || isHeaderContainerKey(key)) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if containsCredentialAnyInContext(child, headerContext) {
				return true
			}
		}
	case string:
		return sanitizeURLString(typed) != typed
	}
	return false
}

func bundleError(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

func credentialImportError(location string) error {
	return bundleError("导入失败：%s 中包含认证信息，请删除 Authorization、api_key、token、secret 或 password 后再导入", location)
}
