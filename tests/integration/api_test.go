// Package integration 通过真实 HTTP 路由验证接入、消息、提示词与纪律契约。
package integration

import (
	"aiagent_channelgo_mcp/internal/api"
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/identity"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyDir(t *testing.T, src, dst string) string {
	t.Helper()
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyDir(t, from, to)
			continue
		}
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func testServer(t *testing.T) *api.Server {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = filepath.Join(tmp, "data")
	cfg.HintsDir = copyDir(t, filepath.Join("..", "..", "hints"), filepath.Join(tmp, "hints"))
	cfg.PubcodexDir = copyDir(t, filepath.Join("..", "..", ".pubcodex"), filepath.Join(tmp, "pubcodex"))
	s, err := api.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func request(t *testing.T, h http.Handler, method, path string, headers map[string]string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func agentHeaders() map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + identity.BootstrapSecret,
		"X-Vendor-Id":   "workbuddy", "X-Agent-Name": "WorkBuddy", "X-Key-Id": "BOOTSTRAP-LOCAL",
		"X-Project-Id": "default", "Idempotency-Key": "idem-test-1",
	}
}

func adminHeaders() map[string]string {
	return map[string]string{"Authorization": "Bearer channelgo-admin"}
}

func decode(t *testing.T, res *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON: %s", res.Body.String())
	}
	return out
}

func sendBody(scope, mode, typ, vis string) map[string]any {
	target := map[string]any{}
	if mode == "direct" {
		target["agent"] = "agent-b"
	}
	return map[string]any{
		"project_id": "default",
		"delivery":   map[string]any{"mode": mode, "scope": scope, "target": target},
		"message": map[string]any{
			"type": typ, "session_id": "s1", "seq": 1, "ts": "2026-12-03T12:00:00Z",
			"payload": map[string]any{
				"task_id": "t1", "text": "hello", "goal": "g", "expected_output": "o", "handoff_context": "c",
				"accept": true, "state": "running", "progress": 50, "note": "n", "summary": "s",
				"artifacts": []string{"a"}, "error_code": "E", "error_message": "m", "retryable": true,
			},
		},
		"visibility": vis,
	}
}

func TestIdentityAndProjectValidation(t *testing.T) {
	h := testServer(t).Handler()
	headers := agentHeaders()
	delete(headers, "X-Agent-Name")
	res := request(t, h, "GET", "/v1/hello", headers, nil)
	out := decode(t, res)
	if out["code"] != "IDENTITY_MISSING" {
		t.Fatalf("want IDENTITY_MISSING, got %v", out["code"])
	}
	data := out["data"].(map[string]any)
	if data["hints"].(map[string]any)["error"] == "" || data["hints_version"] == "" {
		t.Fatal("拒收时必须回最小修正提示与版本号")
	}

	headers = agentHeaders()
	headers["X-Agent-Name"] = "Imposter"
	if decode(t, request(t, h, "GET", "/v1/hello", headers, nil))["code"] != "IDENTITY_MISMATCH" {
		t.Fatal("身份不一致必须被拒")
	}

	headers = agentHeaders()
	delete(headers, "X-Project-Id")
	if decode(t, request(t, h, "GET", "/v1/hello", headers, nil))["code"] != "PROJECT_MISSING" {
		t.Fatal("项目缺失必须被拒")
	}
}

func TestSendPullAndIdempotency(t *testing.T) {
	h := testServer(t).Handler()
	headers := agentHeaders()

	res := request(t, h, "POST", "/v1/messages/send", headers, sendBody("", "broadcast", "status", "domain"))
	if decode(t, res)["code"] != "BROADCAST_SCOPE_REQUIRED" {
		t.Fatal("无范围广播必须被拒")
	}

	res = request(t, h, "POST", "/v1/messages/send", headers, sendBody("domain", "broadcast", "status", "domain"))
	first := decode(t, res)
	if first["ok"] != true {
		t.Fatalf("发送失败: %v", res.Body.String())
	}
	data := first["data"].(map[string]any)
	if data["hints"] == nil || data["hints_version"] == "" {
		t.Fatal("默认必须下发提示词与版本号")
	}
	id := data["message_id"].(string)

	res = request(t, h, "POST", "/v1/messages/send", headers, sendBody("domain", "broadcast", "status", "domain"))
	if decode(t, res)["data"].(map[string]any)["message_id"] != id {
		t.Fatal("相同幂等键必须返回首次结果")
	}

	pull := map[string]any{"project_id": "default", "limit": 1, "order": "asc"}
	res = request(t, h, "POST", "/v1/messages/pull", headers, pull)
	pdata := decode(t, res)["data"].(map[string]any)
	if pdata["count"] != float64(1) {
		t.Fatalf("最近 1 次拉取失败: %v", res.Body.String())
	}
	cursor := int64(pdata["next_cursor"].(float64))
	pull["filter"] = map[string]any{"after_seq": cursor}
	res = request(t, h, "POST", "/v1/messages/pull", headers, pull)
	if decode(t, res)["data"].(map[string]any)["count"] != float64(0) {
		t.Fatal("游标增量拉取不应重复返回")
	}
	pull["limit"] = 999
	if decode(t, request(t, h, "POST", "/v1/messages/pull", headers, pull))["code"] != "REPLAY_WINDOW_TOO_LARGE" {
		t.Fatal("超限拉取必须明确拒绝")
	}
}

func TestSysPromptSwitch(t *testing.T) {
	h := testServer(t).Handler()
	headers := agentHeaders()
	headers["X-SysPrompt"] = "0"
	res := request(t, h, "POST", "/v1/messages/send", headers, sendBody("domain", "broadcast", "status", "domain"))
	data := decode(t, res)["data"].(map[string]any)
	if _, exists := data["hints"]; exists {
		t.Fatal("sysprompt=0 不应下发场景提示")
	}
	if data["hints_version"] == "" {
		t.Fatal("关闭提示仍需回显版本号")
	}

	res = request(t, h, "POST", "/v1/messages/send", headers, sendBody("", "broadcast", "status", "domain"))
	data = decode(t, res)["data"].(map[string]any)
	if data["hints"].(map[string]any)["error"] == "" {
		t.Fatal("sysprompt=0 下拒收仍须回最小修正提示")
	}

	headers["X-SysPrompt"] = "1"
	res = request(t, h, "POST", "/v1/messages/send", headers, sendBody("domain", "broadcast", "status", "domain"))
	if decode(t, res)["data"].(map[string]any)["hints"] == nil {
		t.Fatal("非 0 值仍须默认下发提示")
	}
}

func TestPrivateMessageVisibility(t *testing.T) {
	h := testServer(t).Handler()
	res := request(t, h, "POST", "/v1/messages/send", agentHeaders(), sendBody("agents", "direct", "status", "private"))
	if decode(t, res)["ok"] != true {
		t.Fatalf("私密消息发送失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/keys", adminHeaders(), map[string]any{
		"name": "c", "vendor_id": "vendor-c", "agent_name": "agent-c", "domain": "default",
		"projects": []string{"default"}, "max_concurrent": 4, "rate_per_sec": 100, "confirm": true,
	})
	kdata := decode(t, res)["data"].(map[string]any)
	secret := kdata["secret"].(string)
	keyID := kdata["key_id"].(string)
	other := map[string]string{
		"Authorization": "Bearer " + secret, "X-Vendor-Id": "vendor-c", "X-Agent-Name": "agent-c",
		"X-Key-Id": keyID, "X-Project-Id": "default",
	}
	res = request(t, h, "POST", "/v1/messages/pull", other, map[string]any{"project_id": "default", "limit": 10, "detail": "full"})
	if decode(t, res)["data"].(map[string]any)["count"] != float64(0) {
		t.Fatalf("第三方不应拉到私密消息: %s", res.Body.String())
	}
	res = request(t, h, "GET", "/v1/admin/audit?project_id=default&action=message.send", adminHeaders(), nil)
	if len(decode(t, res)["data"].(map[string]any)["items"].([]any)) == 0 {
		t.Fatal("私密消息仍需留审计元数据")
	}
}

func TestMemoryConflictAndDecision(t *testing.T) {
	h := testServer(t).Handler()
	body := map[string]any{
		"project_id": "default", "file": "facts/project/overview.json", "fact_id": "project.charter",
		"expected_version": 0, "vendor_id": "workbuddy", "agent_name": "WorkBuddy",
		"commit": "test", "content": "新结论", "confirm": true,
	}
	res := request(t, h, "POST", "/v1/admin/memory", adminHeaders(), body)
	if decode(t, res)["code"] != "MEMORY_CONFLICT" {
		t.Fatalf("版本冲突必须被检出: %s", res.Body.String())
	}
	res = request(t, h, "GET", "/v1/admin/conflicts?project_id=default", adminHeaders(), nil)
	items := decode(t, res)["data"].(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatal("冲突应进入待裁决队列")
	}
	id := items[0].(map[string]any)["id"].(string)
	res = request(t, h, "POST", "/v1/admin/conflicts/decide", adminHeaders(), map[string]any{
		"project_id": "default", "conflict_id": id, "decision": "A",
		"reason": "保留共识", "commit": "manual-test", "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("裁决失败: %s", res.Body.String())
	}
}

func TestAdminLogin(t *testing.T) {
	h := testServer(t).Handler()
	res := request(t, h, "POST", "/v1/admin/login", nil, map[string]any{"user": "admin", "password": "channelgo-admin"})
	data := decode(t, res)["data"].(map[string]any)
	if data["token"] != "channelgo-admin" || data["role"] != "admin" {
		t.Fatalf("管理端登录失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/login", nil, map[string]any{"user": "admin", "password": "wrong"})
	if decode(t, res)["code"] != "ADMIN_LOGIN_FAILED" {
		t.Fatal("错误口令必须被拒")
	}
}

func TestProjectIdentifiersAndRenameNotice(t *testing.T) {
	h := testServer(t).Handler()
	ct := ticket(t, h, map[string]any{"action": "create", "identifier": "demo", "folder": "demo", "name": "演示", "aliases": []string{"show"}})
	res := request(t, h, "POST", "/v1/admin/projects", adminHeaders(), map[string]any{
		"folder": "demo", "name": "演示", "aliases": []string{"show"}, "ticket_id": ct, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("创建项目失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/keys", adminHeaders(), map[string]any{
		"name": "demo-agent", "vendor_id": "workbuddy", "agent_name": "demo-agent", "domain": "default",
		"projects": []string{"demo"}, "max_concurrent": 4, "rate_per_sec": 100, "confirm": true,
	})
	kdata := decode(t, res)["data"].(map[string]any)

	sendWith := func(id, idem string) *httptest.ResponseRecorder {
		headers := map[string]string{
			"Authorization": "Bearer " + kdata["secret"].(string),
			"X-Vendor-Id":   "workbuddy", "X-Agent-Name": "demo-agent",
			"X-Key-Id": kdata["key_id"].(string), "X-Project-Id": id, "Idempotency-Key": idem,
		}
		body := sendBody("domain", "broadcast", "status", "domain")
		body["project_id"] = id
		return request(t, h, "POST", "/v1/messages/send", headers, body)
	}
	for _, id := range []string{"演示", "show", "projects/demo"} {
		res := sendWith(id, "idem-"+id)
		if decode(t, res)["ok"] != true {
			t.Fatalf("用 %s 访问项目失败: %s", id, res.Body.String())
		}
	}

	rt := ticket(t, h, map[string]any{"action": "rename", "identifier": "演示", "name": "新演示"})
	res = request(t, h, "POST", "/v1/admin/project/rename", adminHeaders(), map[string]any{
		"identifier": "演示", "name": "新演示", "ticket_id": rt, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("改名失败: %s", res.Body.String())
	}
	res = sendWith("演示", "idem-old")
	data := decode(t, res)["data"].(map[string]any)
	if decode(t, res)["ok"] != true || data["project_notice"] == nil {
		t.Fatalf("旧名访问应成功且提示新名: %s", res.Body.String())
	}
	if data["project_notice"].(map[string]any)["current"] != "新演示" {
		t.Fatal("提示中应给出当前名称")
	}

	for _, name := range []string{"第二", "第三", "第四", "第五"} {
		rt := ticket(t, h, map[string]any{"action": "rename", "identifier": "新演示", "name": name})
		res = request(t, h, "POST", "/v1/admin/project/rename", adminHeaders(), map[string]any{
			"identifier": "新演示", "name": name, "ticket_id": rt, "confirm": true,
		})
		if decode(t, res)["ok"] != true {
			t.Fatalf("连续改名失败: %s", res.Body.String())
		}
	}
	res = request(t, h, "GET", "/v1/admin/projects", adminHeaders(), nil)
	items := decode(t, res)["data"].(map[string]any)["items"].([]any)
	for _, item := range items {
		p := item.(map[string]any)
		if p["folder"] == "demo" {
			old := p["old_names"].([]any)
			if len(old) != 3 {
				t.Fatalf("旧名应只保留 3 个，实际 %d: %v", len(old), old)
			}
		}
	}
	res = sendWith("演示", "idem-expired")
	if decode(t, res)["code"] != "PROJECT_NOT_FOUND" {
		t.Fatalf("被淘汰的第 4 个旧名应失效: %s", res.Body.String())
	}
}

func TestLogConsoleAggregates(t *testing.T) {
	h := testServer(t).Handler()
	request(t, h, "POST", "/v1/messages/send", agentHeaders(), sendBody("domain", "broadcast", "status", "domain"))
	res := request(t, h, "GET", "/v1/admin/logs?project_id=default&limit=50", adminHeaders(), nil)
	data := decode(t, res)["data"].(map[string]any)
	items := data["items"].([]any)
	if len(items) == 0 {
		t.Fatal("日志窗口应聚合审计与消息事件")
	}
	found := false
	for _, raw := range items {
		entry := raw.(map[string]any)
		if strings.HasPrefix(entry["source"].(string), "message:") {
			found = true
		}
	}
	if !found {
		t.Fatal("日志窗口缺少消息事件")
	}
}

func TestLoginPageIsStandalone(t *testing.T) {
	h := testServer(t).Handler()
	res := request(t, h, "GET", "/login", nil, nil)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "id=\"app\"") || !strings.Contains(res.Body.String(), "/assets/login-") {
		t.Fatalf("独立登录页不可用: %d %s", res.Code, res.Body.String())
	}
	res = request(t, h, "GET", "/", nil, nil)
	if strings.Contains(res.Body.String(), "id=\"password\"") {
		t.Fatal("操控台主页不应再内嵌登录表单")
	}
}

func TestDisciplineReportEndpoint(t *testing.T) {
	h := testServer(t).Handler()
	res := request(t, h, "GET", "/v1/admin/discipline", map[string]string{"Authorization": "Bearer channelgo-readonly"}, nil)
	out := decode(t, res)
	if out["ok"] != true || !strings.Contains(res.Body.String(), "passed") {
		t.Fatal("纪律报告接口不可用")
	}
}
