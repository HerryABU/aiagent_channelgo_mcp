package catalog

import (
	"path/filepath"
	"strings"
	"testing"
)

// newStore 在临时目录里建空登记表，返回 store 与文件路径。
func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "catalog.json")
	s, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, path
}

func TestPresetsSeeded(t *testing.T) {
	s, _ := newStore(t)
	if len(s.Vendors()) < 5 {
		t.Fatalf("内置厂商未写入: %v", s.Vendors())
	}
	if v := s.Vendor("workbuddy"); v == nil || !v.Builtin {
		t.Fatalf("workbuddy 预置缺失或未标记内置: %+v", v)
	}
}

func TestPresetMergeKeepsUserEdits(t *testing.T) {
	s, path := newStore(t)
	edited := *s.Vendor("codex")
	edited.Notes = "自定义备注"
	if _, err := s.SaveVendor(edited); err != nil {
		t.Fatalf("SaveVendor: %v", err)
	}
	reloaded, err := New(path)
	if err != nil {
		t.Fatalf("重新载入: %v", err)
	}
	if got := reloaded.Vendor("codex"); got == nil || got.Notes != "自定义备注" {
		t.Fatalf("重新载入覆盖了用户改动: %+v", got)
	}
}

func TestSaveVendorValidation(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.SaveVendor(Vendor{ID: "X Y", Name: "bad"}); err == nil {
		t.Fatal("非法 ID 应报错")
	}
	if _, err := s.SaveVendor(Vendor{ID: "acme"}); err == nil {
		t.Fatal("缺名称应报错")
	}
	v, err := s.SaveVendor(Vendor{ID: "Acme", Name: "Acme Agent", Kind: "unknown", Agents: []string{" a ", "a"}})
	if err != nil {
		t.Fatalf("SaveVendor: %v", err)
	}
	if v.ID != "acme" || v.Kind != "other" || len(v.Agents) != 1 || v.Agents[0] != "a" {
		t.Fatalf("ID/Kind/Agents 归一化不正确: %+v", v)
	}
}

func TestDeleteVendorBuiltinLocked(t *testing.T) {
	s, _ := newStore(t)
	if err := s.DeleteVendor("workbuddy"); err == nil || !strings.Contains(err.Error(), "内置") {
		t.Fatalf("内置厂商应拒绝删除: %v", err)
	}
	if _, err := s.SaveVendor(Vendor{ID: "acme", Name: "Acme"}); err != nil {
		t.Fatalf("SaveVendor: %v", err)
	}
	if err := s.DeleteVendor("acme"); err != nil {
		t.Fatalf("DeleteVendor: %v", err)
	}
	if s.Vendor("acme") != nil {
		t.Fatal("删除后仍存在")
	}
}

func TestTemplateScopeAndEffective(t *testing.T) {
	s, _ := newStore(t)
	if s.Effective("workbuddy") != nil {
		t.Fatal("初始不应有生效模板")
	}
	if _, err := s.SaveTemplate(Template{Scope: "global", Body: "全局 {{base_url}}"}); err != nil {
		t.Fatalf("全局模板: %v", err)
	}
	if got := s.Effective("codex"); got == nil || got.ID != "global" {
		t.Fatalf("厂商无模板时应回退全局: %+v", got)
	}
	if _, err := s.SaveTemplate(Template{Scope: "vendor", VendorID: "Codex", Body: "codex {{vendor_id}}"}); err != nil {
		t.Fatalf("厂商模板: %v", err)
	}
	got := s.Effective("codex")
	if got == nil || got.ID != "vendor:codex" || got.VendorID != "codex" {
		t.Fatalf("厂商模板应优先于全局: %+v", got)
	}
}

func TestTemplateRequiresVendorAndBody(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.SaveTemplate(Template{Scope: "vendor", Body: "x"}); err == nil {
		t.Fatal("厂商模板缺 vendor_id 应报错")
	}
	if _, err := s.SaveTemplate(Template{Scope: "vendor", VendorID: "nope", Body: "x"}); err == nil {
		t.Fatal("厂商不存在应报错")
	}
	if _, err := s.SaveTemplate(Template{Scope: "global", Body: "   "}); err == nil {
		t.Fatal("空正文应报错")
	}
}

func TestGlobalTemplateIgnoresVendorArg(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.SaveTemplate(Template{Scope: "global", Body: "全局"}); err != nil {
		t.Fatalf("保存全局模板: %v", err)
	}
	// 显式 global 模板不应因为调用方顺带传了 vendor_id 就退化成厂商模板查询。
	if got := s.Template("global", "codex"); got == nil || got.Body != "全局" {
		t.Fatalf("显式 global 查询失败: %+v", got)
	}
	if got := s.Template("", ""); got == nil || got.Scope != "global" {
		t.Fatalf("空 scope 应回退全局: %+v", got)
	}
}

func TestDeleteTemplateFallsBack(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.SaveTemplate(Template{Scope: "vendor", VendorID: "codex", Body: "codex"}); err != nil {
		t.Fatalf("保存: %v", err)
	}
	if err := s.DeleteTemplate("vendor", "codex"); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if s.Effective("codex") != nil {
		t.Fatal("删除后应无生效模板")
	}
}

func TestRenderKeepsUnknownPlaceholders(t *testing.T) {
	out := Render("a={{base_url}} b={{typo}}", map[string]string{"base_url": "http://x"})
	if out != "a=http://x b={{typo}}" {
		t.Fatalf("渲染结果不符: %q", out)
	}
}

func TestDefaultBodyUsesKnownVars(t *testing.T) {
	known := map[string]bool{}
	for _, v := range Variables() {
		known[v.Name] = true
	}
	body := DefaultBody()
	for _, part := range strings.Split(body, "{{")[1:] {
		name := part[:strings.Index(part, "}}")]
		if !known[name] {
			t.Fatalf("默认模板使用了未声明变量 %q", name)
		}
	}
}
