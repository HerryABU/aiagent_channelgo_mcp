package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

// Triple 是身份纪律要求的最小身份三元组，必须由发起方声明。
type Triple struct {
	VendorID  string `json:"vendor_id"`
	AgentName string `json:"agent_name"`
	KeyID     string `json:"key_id"`
}

// FromHeaders 读取身份请求头，返回三元组与缺失字段名列表。
func FromHeaders(h http.Header) (Triple, []string) {
	t := Triple{
		VendorID:  h.Get("X-Vendor-Id"),
		AgentName: h.Get("X-Agent-Name"),
		KeyID:     h.Get("X-Key-Id"),
	}
	var missing []string
	if t.VendorID == "" {
		missing = append(missing, "X-Vendor-Id")
	}
	if t.AgentName == "" {
		missing = append(missing, "X-Agent-Name")
	}
	if t.KeyID == "" {
		missing = append(missing, "X-Key-Id")
	}
	return t, missing
}

// Bearer 解析 Authorization: Bearer <access_key>。
func Bearer(h http.Header) string {
	const p = "Bearer "
	v := h.Get("Authorization")
	if len(v) > len(p) && v[:len(p)] == p {
		return v[len(p):]
	}
	return ""
}

// Hash 返回 key 的 SHA-256 摘要；明文不落盘。
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// LastFour 返回可安全展示的 key 后四位。
func LastFour(secret string) string {
	if len(secret) <= 4 {
		return secret
	}
	return secret[len(secret)-4:]
}
