// Package vision_playground checks image inputs used by the gateway playground.
package vision_playground

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const MaxImageBytes = 5 << 20

// CheckMessages detects images throughout the conversation without rewriting
// their content, so provider-specific image options survive forwarding.
func CheckMessages(data json.RawMessage) (bool, error) {
	if len(data) == 0 {
		return false, nil
	}
	var messages []struct {
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &messages); err != nil {
		return false, fmt.Errorf("messages 必须是消息数组")
	}
	hasImages := false
	for _, message := range messages {
		content := bytes.TrimSpace(message.Content)
		if len(content) == 0 || content[0] != '[' {
			continue
		}
		var parts []struct {
			Type     string `json:"type"`
			ImageURL struct {
				URL string `json:"url"`
			} `json:"image_url"`
		}
		if err := json.Unmarshal(content, &parts); err != nil {
			return false, fmt.Errorf("消息内容数组格式无效")
		}
		for _, part := range parts {
			if part.Type != "image_url" {
				continue
			}
			hasImages = true
			if err := checkImageURL(part.ImageURL.URL); err != nil {
				return false, err
			}
		}
	}
	return hasImages, nil
}

func checkImageURL(value string) error {
	if !strings.HasPrefix(value, "data:") {
		parsed, err := url.Parse(value)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("image_url.url 必须是 HTTP(S) 图片地址或 Base64 图片数据")
		}
		return nil
	}
	header, encoded, found := strings.Cut(value, ",")
	switch header {
	case "data:image/png;base64", "data:image/jpeg;base64", "data:image/gif;base64", "data:image/webp;base64":
	default:
		return fmt.Errorf("图片仅支持 PNG、JPEG、GIF 和 WebP 的 Base64 数据")
	}
	if !found || encoded == "" {
		return fmt.Errorf("图片 Base64 数据不能为空")
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(MaxImageBytes) {
		return fmt.Errorf("单张图片不能超过 5 MiB")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("图片 Base64 数据无效")
	}
	if len(decoded) > MaxImageBytes {
		return fmt.Errorf("单张图片不能超过 5 MiB")
	}
	return nil
}
