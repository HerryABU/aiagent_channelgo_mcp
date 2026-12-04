package integration

import (
	"net/http"
	"strings"
	"testing"
)

func TestRoomsAndKeyPrompt(t *testing.T) {
	h := testServer(t).Handler()

	res := request(t, h, "POST", "/v1/admin/rooms", adminHeaders(), map[string]any{
		"project_id": "default", "id": "design", "name": "设计评审", "topic": "UI 走查", "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("创建房间失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/rooms", adminHeaders(), map[string]any{
		"project_id": "default", "id": "design", "name": "重复", "confirm": true,
	})
	if decode(t, res)["code"] != "ROOM_CONFLICT" {
		t.Fatalf("重复房间 ID 必须拒绝: %s", res.Body.String())
	}

	const secret = "cgk_custom_secret_1234567890"
	res = request(t, h, "POST", "/v1/admin/keys", adminHeaders(), map[string]any{
		"name": "设计助手", "vendor_id": "google", "agent_name": "Gemini", "domain": "default",
		"projects": []string{"default"}, "rooms": []string{"design"},
		"rate_per_sec": 50, "max_concurrent": 4, "secret": secret, "confirm": true,
	})
	out := decode(t, res)
	if out["ok"] != true {
		t.Fatalf("签发自定义 key 失败: %s", res.Body.String())
	}
	data := out["data"].(map[string]any)
	keyID := data["key_id"].(string)
	if data["secret"] != secret {
		t.Fatalf("自定义明文未生效: %v", data["secret"])
	}
	text := data["prompt"].(string)
	for _, want := range []string{secret, keyID, "design", "设计评审", "Idempotency-Key"} {
		if !strings.Contains(text, want) {
			t.Fatalf("提示词缺少 %q:\n%s", want, text)
		}
	}

	agent := map[string]string{
		"Authorization": "Bearer " + secret, "X-Vendor-Id": "google", "X-Agent-Name": "Gemini",
		"X-Key-Id": keyID, "X-Project-Id": "default", "Idempotency-Key": "room-idem-1",
	}
	body := sendBody("domain", "broadcast", "status", "domain")
	body["message"].(map[string]any)["session_id"] = "design"
	res = request(t, h, "POST", "/v1/messages/send", agent, body)
	if decode(t, res)["ok"] != true {
		t.Fatalf("授权房间内发送失败: %s", res.Body.String())
	}

	body["message"].(map[string]any)["session_id"] = "other"
	agent["Idempotency-Key"] = "room-idem-2"
	res = request(t, h, "POST", "/v1/messages/send", agent, body)
	if decode(t, res)["code"] != "ROOM_FORBIDDEN" {
		t.Fatalf("未授权房间必须拒绝: %s", res.Body.String())
	}

	res = request(t, h, "POST", "/v1/messages/pull", agent, map[string]any{"project_id": "default", "limit": 10})
	if decode(t, res)["code"] != "ROOM_REQUIRED" {
		t.Fatalf("绑定房间的 key 拉取必须指定 session_id: %s", res.Body.String())
	}

	res = request(t, h, "GET", "/v1/admin/rooms?project_id=default", adminHeaders(), nil)
	items := decode(t, res)["data"].(map[string]any)["items"].([]any)
	found := false
	for _, item := range items {
		room := item.(map[string]any)
		if room["id"] == "design" {
			found = true
			if room["count"].(float64) < 1 {
				t.Fatalf("房间消息统计未累计: %v", room)
			}
		}
	}
	if !found {
		t.Fatal("房间列表缺少 design")
	}

	res = request(t, h, "GET", "/v1/admin/room?project_id=default&room_id=design", adminHeaders(), nil)
	detail := decode(t, res)["data"].(map[string]any)
	if detail["count"].(float64) < 1 {
		t.Fatalf("房间明细缺少消息: %s", res.Body.String())
	}

	res = request(t, h, "POST", "/v1/admin/key/update", adminHeaders(), map[string]any{
		"id": keyID, "rate_per_sec": 80, "max_concurrent": 6, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("修改 key 规则失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/key/update", adminHeaders(), map[string]any{
		"id": keyID, "rate_per_sec": 80, "max_concurrent": 6, "confirm": true,
	})
	if decode(t, res)["code"] != "KEY_NO_CHANGE" {
		t.Fatalf("重复设置相同规则必须拒绝: %s", res.Body.String())
	}

	res = request(t, h, "POST", "/v1/admin/key/prompt", adminHeaders(), map[string]any{
		"id": keyID, "secret": "cgk_wrong_secret_0000000000",
	})
	if decode(t, res)["code"] != "KEY_SECRET_MISMATCH" {
		t.Fatalf("错误明文应被拒绝: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/key/prompt", adminHeaders(), map[string]any{"id": keyID})
	if !strings.Contains(decode(t, res)["data"].(map[string]any)["prompt"].(string), "请粘贴该 key 的明文") {
		t.Fatalf("无明文时应给出占位符: %s", res.Body.String())
	}

	res = request(t, h, "POST", "/v1/admin/key/status", adminHeaders(), map[string]any{
		"id": keyID, "status": "frozen", "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("冻结 key 失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/messages/pull", agent, map[string]any{
		"project_id": "default", "limit": 10, "filter": map[string]any{"session_id": "design"},
	})
	if res.Code != http.StatusForbidden {
		t.Fatalf("冻结后应拒绝访问: %d %s", res.Code, res.Body.String())
	}
}
