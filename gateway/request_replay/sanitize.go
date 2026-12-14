package request_replay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	// MaxBundleBytes bounds uploaded replay bundles. It is deliberately larger
	// than a history snapshot because bundles can carry a response excerpt and
	// a generated curl command.
	MaxBundleBytes = 8 << 20

	// MaxResponseContentBytes keeps response summaries useful while preventing
	// an accidental full transcript from becoming part of a portable bundle.
	MaxResponseContentBytes = 16 << 10
)

var (
	// These expressions are intentionally conservative. They operate on the
	// command text only and never execute a pasted command.
	curlHeaderCredentialRE = regexp.MustCompile(`(?i)(?m)([-]{1,2}(?:H|header)(?:=|\s+))(["']?)([^:\r\n"']*(?:authorization|auth|api[_-]?key|x-api-key|token|secret|password|credential|cookie|bearer|private[_-]?key|access[_-]?key)[^:\r\n"']*:\s*)[^\r\n"']*(["']?)`)
	curlJSONCredentialRE   = regexp.MustCompile(`(?i)("(?:authorization|auth|api[_-]?key|x-api-key|access[_-]?key|private[_-]?key|token|secret|password|credential|cookie|bearer|[a-z0-9_-]*(?:token|secret|credential))"\s*:\s*")((?:\\.|[^"\\])*)(")`)
	curlQueryCredentialRE  = regexp.MustCompile(`(?i)([?&](?:api[_-]?key|x-api-key|token|secret|password|authorization|key)=)[^&#\s"']+`)
	curlUserInfoRE         = regexp.MustCompile(`(?i)(https?://)([^/@\s"']+):([^/@\s"']+)@`)
	curlURLRE              = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
)

// SensitiveKey reports whether a JSON object key can carry a credential.
// Matching is case-insensitive and accepts common snake-case, kebab-case, and
// camel-case spellings. Generic keys such as "key" and container keys such as
// "headers" are intentionally handled by their surrounding context.
func SensitiveKey(key string) bool {
	normalized := normalizeKey(key)
	if normalized == "" {
		return false
	}
	switch normalized {
	case "authorization", "apikey", "xapikey", "token", "secret", "password", "credential", "cookie", "bearer", "auth", "authentication":
		return true
	}
	for _, suffix := range []string{
		"authorization", "apikey", "apitoken", "accesstoken", "refreshtoken",
		"clienttoken", "bearertoken", "idtoken", "token", "secret", "password",
		"credential", "privatekey", "accesskey", "cookie", "oauthtoken",
	} {
		if strings.HasSuffix(normalized, suffix) {
			return true
		}
	}
	return false
}

func normalizeKey(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(key)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func queryCredentialKey(key string) bool {
	normalized := normalizeKey(key)
	if normalized == "" {
		return false
	}
	if SensitiveKey(normalized) {
		return true
	}
	// Query strings commonly use "access_key" and "key" for provider auth.
	// The generic key suffix is restricted to URL query context and does not
	// affect ordinary JSON configuration fields.
	return normalized == "key" || strings.HasSuffix(normalized, "key")
}

// SanitizeRequest recursively removes credential-bearing fields and headers
// while preserving all other JSON fields. URL strings have credential query
// parameters and userinfo removed as well.
func SanitizeRequest(input map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if input == nil {
		return nil, nil
	}
	value, err := sanitizeObject(input)
	if err != nil {
		return nil, err
	}
	result, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("请求对象格式无效")
	}
	return rawObject(result), nil
}

// SanitizeRequestJSON validates and sanitizes a JSON request object.
func SanitizeRequestJSON(data []byte) ([]byte, error) {
	var input map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("请求 JSON 格式无效，请确认文件内容完整后再试")
	}
	if err := ensureEOF(decoder); err != nil {
		return nil, fmt.Errorf("请求 JSON 必须只包含一个对象，请删除多余内容后再试")
	}
	if input == nil {
		return nil, fmt.Errorf("请求内容必须是 JSON 对象，请重新导出请求")
	}
	clean, err := SanitizeRequest(input)
	if err != nil {
		return nil, err
	}
	return json.Marshal(clean)
}

func sanitizeObject(input map[string]json.RawMessage) (any, error) {
	output := make(map[string]any, len(input))
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if SensitiveKey(key) {
			continue
		}
		value, err := sanitizeRawWithContext(input[key], isHeaderContainerKey(key))
		if err != nil {
			return nil, err
		}
		output[key] = value
	}
	return output, nil
}

func sanitizeRaw(raw json.RawMessage) (any, error) {
	return sanitizeRawWithContext(raw, false)
}

func sanitizeRawWithContext(raw json.RawMessage, headerContext bool) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("请求字段包含无效 JSON，请重新导出请求")
	}
	if err := ensureEOF(decoder); err != nil {
		return nil, fmt.Errorf("请求字段包含多余 JSON 内容，请重新导出请求")
	}
	return sanitizeValue(value, headerContext)
}

func sanitizeValue(value any, headerContext bool) (any, error) {
	switch typed := value.(type) {
	case map[string]any:
		output := make(map[string]any, len(typed))
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if SensitiveKey(key) || (headerContext && sensitiveHeaderKey(key)) {
				continue
			}
			clean, err := sanitizeValue(typed[key], headerContext || isHeaderContainerKey(key))
			if err != nil {
				return nil, err
			}
			output[key] = clean
		}
		return output, nil
	case []any:
		output := make([]any, len(typed))
		for index, item := range typed {
			clean, err := sanitizeValue(item, headerContext)
			if err != nil {
				return nil, err
			}
			output[index] = clean
		}
		return output, nil
	case string:
		return sanitizeURLString(typed), nil
	default:
		return value, nil
	}
}

func isHeaderContainerKey(key string) bool {
	switch normalizeKey(key) {
	case "header", "headers", "httpheaders", "requestheaders", "responseheaders":
		return true
	default:
		return false
	}
}

func sensitiveHeaderKey(key string) bool {
	normalized := normalizeKey(key)
	if normalized == "" {
		return false
	}
	if SensitiveKey(normalized) {
		return true
	}
	for _, marker := range []string{
		"authorization", "apikey", "token", "secret", "password", "cookie",
		"credential", "privatekey", "accesskey",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return normalized == "key"
}

func rawObject(input map[string]any) map[string]json.RawMessage {
	output := make(map[string]json.RawMessage, len(input))
	for key, value := range input {
		encoded, _ := json.Marshal(value)
		output[key] = encoded
	}
	return output
}

func sanitizeURLString(value string) string {
	candidate := strings.TrimSpace(value)
	if candidate == "" {
		return value
	}
	schemeEnd := strings.Index(candidate, "://")
	if schemeEnd < 0 || (!strings.EqualFold(candidate[:schemeEnd], "http") && !strings.EqualFold(candidate[:schemeEnd], "https")) {
		return value
	}
	changed := false
	authorityStart := schemeEnd + 3
	authorityEnd := len(candidate)
	if relativeEnd := strings.IndexAny(candidate[authorityStart:], "/?#"); relativeEnd >= 0 {
		authorityEnd = authorityStart + relativeEnd
	}
	authority := candidate[authorityStart:authorityEnd]
	if authority == "" {
		return value
	}
	if userInfoEnd := strings.LastIndexByte(authority, '@'); userInfoEnd >= 0 {
		authority = authority[userInfoEnd+1:]
		changed = true
	}
	rest := candidate[authorityEnd:]
	fragment := ""
	if fragmentStart := strings.IndexByte(rest, '#'); fragmentStart >= 0 {
		fragment = rest[fragmentStart:]
		rest = rest[:fragmentStart]
	}
	queryStart := strings.IndexByte(rest, '?')
	if queryStart >= 0 {
		query, removed := sanitizeURLQuery(rest[queryStart+1:])
		if removed {
			rest = rest[:queryStart]
			if query != "" {
				rest += "?" + query
			}
			changed = true
		}
	}
	if !changed {
		return value
	}
	return candidate[:authorityStart] + authority + rest + fragment
}

func sanitizeURLQuery(rawQuery string) (string, bool) {
	var safeParts []string
	changed := false
	for _, ampersandPart := range strings.Split(rawQuery, "&") {
		for _, part := range strings.Split(ampersandPart, ";") {
			key := part
			if equals := strings.IndexByte(key, '='); equals >= 0 {
				key = key[:equals]
			}
			decodedKey, err := url.QueryUnescape(key)
			if err != nil || queryCredentialKey(decodedKey) {
				changed = true
				continue
			}
			if part != "" {
				safeParts = append(safeParts, part)
			}
		}
	}
	if !changed {
		return rawQuery, false
	}
	return strings.Join(safeParts, "&"), true
}

// SanitizeCurl strips credential-bearing headers, query parameters, userinfo,
// and JSON body fields from a command without executing or shell-parsing it.
func SanitizeCurl(command string) string {
	if command == "" {
		return ""
	}
	clean := curlHeaderCredentialRE.ReplaceAllString(command, `$1$2$3[REDACTED]$4`)
	clean = curlJSONCredentialRE.ReplaceAllString(clean, `${1}[REDACTED]${3}`)
	clean = curlQueryCredentialRE.ReplaceAllString(clean, `${1}[REDACTED]`)
	clean = curlUserInfoRE.ReplaceAllString(clean, `${1}`)
	clean = curlURLRE.ReplaceAllStringFunc(clean, sanitizeURLString)
	return clean
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return fmt.Errorf("多余 JSON")
	} else if err != io.EOF {
		return err
	}
	return nil
}
