package integration

import "testing"

// TestOverviewAggregates 验证首页概览把项目、房间、会话、消息与 git 统计一起返回。
func TestOverviewAggregates(t *testing.T) {
	h := testServer(t).Handler()
	if out := decode(t, request(t, h, "POST", "/v1/messages/send", agentHeaders(), sendBody("domain", "broadcast", "status", "domain"))); out["ok"] != true {
		t.Fatalf("发送消息失败: %v", out)
	}

	res := request(t, h, "GET", "/v1/admin/overview", adminHeaders(), nil)
	out := decode(t, res)
	if out["ok"] != true {
		t.Fatalf("概览接口失败: %v", out)
	}
	data := out["data"].(map[string]any)
	totals := data["totals"].(map[string]any)
	if totals["projects"].(float64) < 1 {
		t.Fatalf("项目数应至少为 1: %v", totals)
	}
	if totals["sessions"].(float64) < 1 || totals["messages"].(float64) < 1 {
		t.Fatalf("会话与消息数应统计到刚发送的消息: %v", totals)
	}
	if _, ok := data["git"].(map[string]any); !ok {
		t.Fatalf("概览应返回仓库级 git 统计: %v", data["git"])
	}

	found := false
	for _, raw := range data["items"].([]any) {
		item := raw.(map[string]any)
		if item["folder"] != "default" {
			continue
		}
		found = true
		for _, key := range []string{"name", "rooms", "sessions", "messages", "keys", "last_at", "git"} {
			if _, ok := item[key]; !ok {
				t.Fatalf("项目条目缺少 %s: %v", key, item)
			}
		}
		if item["last_at"] == "" {
			t.Fatalf("发过消息后应回显最近活动时间: %v", item)
		}
		if item["git"].(map[string]any)["scope"] == nil && item["git"].(map[string]any)["available"] == true {
			t.Fatalf("项目 git 统计应标注统计范围: %v", item["git"])
		}
		if item["git"].(map[string]any)["available"] != true && item["git"].(map[string]any)["error"] == nil {
			t.Fatalf("git 不可用时应说明原因: %v", item["git"])
		}
	}
	if !found {
		t.Fatalf("概览应包含 default 项目: %v", data["items"])
	}
}

// TestOverviewRequiresAdmin 确保概览不向未授权请求泄露统计。
func TestOverviewRequiresAdmin(t *testing.T) {
	h := testServer(t).Handler()
	out := decode(t, request(t, h, "GET", "/v1/admin/overview", nil, nil))
	if out["ok"] == true {
		t.Fatalf("未授权请求不应成功: %v", out)
	}
}
