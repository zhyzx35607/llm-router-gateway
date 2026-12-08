package vision_playground

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestCheckMessages(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		bad  bool
	}{
		{name: "PNG", url: "data:image/png;base64,aGVsbG8="},
		{name: "JPEG", url: "data:image/jpeg;base64,aGVsbG8="},
		{name: "WebP", url: "data:image/webp;base64,aGVsbG8="},
		{name: "GIF", url: "data:image/gif;base64,aGVsbG8="},
		{name: "远程图片", url: "https://example.com/picture.png"},
		{name: "空数据", url: "data:image/png;base64,", bad: true},
		{name: "损坏编码", url: "data:image/png;base64,%%%", bad: true},
		{name: "不支持格式", url: "data:image/svg+xml;base64,aGVsbG8=", bad: true},
		{name: "超大图片", url: "data:image/png;base64," + strings.Repeat("A", base64.StdEncoding.EncodedLen(MaxImageBytes+1)), bad: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, _ := json.Marshal([]any{
				map[string]any{"role": "user", "content": []any{map[string]any{"type": "image_url", "image_url": map[string]string{"url": test.url}}}},
				map[string]any{"role": "assistant", "content": "上一轮回答"},
				map[string]any{"role": "user", "content": "继续看同一张图"},
			})
			hasImages, err := CheckMessages(data)
			if (err != nil) != test.bad || (!test.bad && !hasImages) {
				t.Fatalf("hasImages=%v err=%v", hasImages, err)
			}
		})
	}
	if hasImages, err := CheckMessages(json.RawMessage(`[{"role":"user","content":"新对话"}]`)); err != nil || hasImages {
		t.Fatalf("text conversation hasImages=%v err=%v", hasImages, err)
	}
}
