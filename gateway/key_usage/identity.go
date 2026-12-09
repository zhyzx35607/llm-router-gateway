// Package key_usage identifies inbound API keys without retaining their values.
package key_usage

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	UnkeyedID       = "key_unkeyed"
	LegacyUnknownID = "key_legacy_unknown"
)

// IDFromRequest returns a stable, non-reversible identifier for the caller key.
// The key itself is never returned or persisted by this package.
func IDFromRequest(r *http.Request) string {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return IDFromKey(parts[1])
	}
	if key := strings.TrimSpace(r.Header.Get("X-API-Key")); key != "" {
		return IDFromKey(key)
	}
	return ""
}

// IDFromKey returns a full SHA-256 identifier prefixed to distinguish it from
// provider API keys and from the original key value.
func IDFromKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(key))
	return "key_" + hex.EncodeToString(digest[:])
}

// Label returns a short display label that does not reveal the original key.
func Label(id string) string {
	if id == UnkeyedID {
		return "未提供密钥"
	}
	if id == LegacyUnknownID {
		return "历史记录（密钥未知）"
	}
	if !ValidID(id) {
		return "未知密钥"
	}
	return "密钥 · " + id[len("key_"):len("key_")+8]
}

// ValidID reports whether id has the format produced by IDFromKey.
func ValidID(id string) bool {
	if len(id) != len("key_")+sha256.Size*2 || !strings.HasPrefix(id, "key_") {
		return false
	}
	_, err := hex.DecodeString(id[len("key_"):])
	return err == nil
}
