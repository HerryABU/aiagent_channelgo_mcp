package integration

import (
	"net/http"
	"testing"
)

func ticket(t *testing.T, h interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}, body map[string]any) string {
	t.Helper()
	res := request(t, h, "POST", "/v1/admin/project/change/prepare", adminHeaders(), body)
	if res.Code != 200 || res.Body.Len() == 0 {
		t.Fatalf("前置票据无响应: status=%d body=%q", res.Code, res.Body.String())
	}
	data := decode(t, res)["data"].(map[string]any)
	if data["ticket"] == nil {
		t.Fatalf("前置票据失败: %s", res.Body.String())
	}
	return data["ticket"].(map[string]any)["ticket_id"].(string)
}

func TestProjectChangeTicketGuard(t *testing.T) {
	h := testServer(t).Handler()
	body := map[string]any{"folder": "guard", "name": "受控", "aliases": []string{"g"}, "confirm": true}
	res := request(t, h, "POST", "/v1/admin/projects", adminHeaders(), body)
	if decode(t, res)["code"] != "CHANGE_TICKET_REQUIRED" {
		t.Fatalf("无前置票据必须拒绝: %s", res.Body.String())
	}
	id := ticket(t, h, map[string]any{"action": "create", "identifier": "guard", "folder": "guard", "name": "受控", "aliases": []string{"g"}})
	body["ticket_id"] = id
	body["confirm"] = true
	res = request(t, h, "POST", "/v1/admin/projects", adminHeaders(), body)
	if decode(t, res)["ok"] != true {
		t.Fatalf("票据创建失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/projects", adminHeaders(), body)
	if decode(t, res)["code"] != "CHANGE_TICKET_USED" {
		t.Fatal("票据一次性使用必须生效")
	}
	id2 := ticket(t, h, map[string]any{"action": "rename", "identifier": "guard", "name": "受控"})
	res = request(t, h, "POST", "/v1/admin/project/rename", adminHeaders(), map[string]any{
		"identifier": "guard", "name": "受控", "ticket_id": id2, "confirm": true,
	})
	if decode(t, res)["code"] != "PROJECT_NO_CHANGE" {
		t.Fatal("重复设置相同名称必须拒绝")
	}
}

func TestProjectFolderMajorChangeAndDelete(t *testing.T) {
	h := testServer(t).Handler()
	create := map[string]any{"action": "create", "identifier": "demo2", "folder": "demo2", "name": "演示二", "aliases": []string{"d2"}}
	ct := ticket(t, h, create)
	res := request(t, h, "POST", "/v1/admin/projects", adminHeaders(), map[string]any{
		"folder": "demo2", "name": "演示二", "aliases": []string{"d2"}, "ticket_id": ct, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("创建项目失败: %s", res.Body.String())
	}
	res = request(t, h, "POST", "/v1/admin/keys", adminHeaders(), map[string]any{
		"name": "folder-agent", "vendor_id": "workbuddy", "agent_name": "folder-agent", "domain": "default",
		"projects": []string{"demo2"}, "max_concurrent": 4, "rate_per_sec": 100, "confirm": true,
	})
	key := decode(t, res)["data"].(map[string]any)
	headers := map[string]string{
		"Authorization": "Bearer " + key["secret"].(string), "X-Vendor-Id": "workbuddy",
		"X-Agent-Name": "folder-agent", "X-Key-Id": key["key_id"].(string),
		"X-Project-Id": "演示二", "Idempotency-Key": "folder-1",
	}
	body := sendBody("domain", "broadcast", "status", "domain")
	body["project_id"] = "演示二"
	request(t, h, "POST", "/v1/messages/send", headers, body)

	prep := map[string]any{"action": "folder", "identifier": "demo2", "folder": "demo3"}
	ft := ticket(t, h, prep)
	res = request(t, h, "POST", "/v1/admin/project/folder", adminHeaders(), map[string]any{
		"identifier": "demo2", "folder": "demo3", "ticket_id": ft, "confirm": true,
	})
	if decode(t, res)["code"] != "MAJOR_CHANGE_CONFIRM_REQUIRED" {
		t.Fatal("重大变更缺少确认必须拒绝")
	}
	ft = ticket(t, h, prep)
	res = request(t, h, "POST", "/v1/admin/project/folder", adminHeaders(), map[string]any{
		"identifier": "demo2", "folder": "demo3", "reason": "目录重划", "major_confirm": "重大变更",
		"ticket_id": ft, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("文件夹重大变更失败: %s", res.Body.String())
	}
	headers["X-Project-Id"] = "demo2"
	headers["Idempotency-Key"] = "folder-2"
	body["project_id"] = "demo2"
	res = request(t, h, "POST", "/v1/messages/send", headers, body)
	sent := decode(t, res)
	if sent["ok"] != true || sent["data"].(map[string]any)["project_notice"] == nil {
		t.Fatalf("旧文件夹仍应可访问并提示新标识: %s", res.Body.String())
	}
	headers["X-Project-Id"] = "demo3"
	res = request(t, h, "POST", "/v1/messages/pull", headers, map[string]any{"project_id": "demo3", "limit": 10})
	if decode(t, res)["data"].(map[string]any)["count"] != float64(2) {
		t.Fatalf("文件夹变更后归档应迁移: %s", res.Body.String())
	}

	dt := ticket(t, h, map[string]any{"action": "delete", "identifier": "demo3"})
	res = request(t, h, "POST", "/v1/admin/project/delete", adminHeaders(), map[string]any{
		"identifier": "demo3", "ticket_id": dt, "confirm": true,
	})
	if decode(t, res)["ok"] != true {
		t.Fatalf("删除项目失败: %s", res.Body.String())
	}
	res = request(t, h, "GET", "/v1/admin/projects", adminHeaders(), nil)
	for _, raw := range decode(t, res)["data"].(map[string]any)["items"].([]any) {
		if raw.(map[string]any)["folder"] == "demo3" {
			t.Fatal("已删除项目不应出现在列表")
		}
	}
	res = request(t, h, "POST", "/v1/messages/pull", headers, map[string]any{"project_id": "demo3", "limit": 1})
	if decode(t, res)["code"] != "PROJECT_NOT_FOUND" {
		t.Fatal("已删除项目标识应失效")
	}
}
