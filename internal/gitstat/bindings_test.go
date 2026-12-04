package gitstat

import (
	"path/filepath"
	"testing"
)

// TestBindingSetAndDelete 绑定要能落盘、能读回、能解绑。
func TestBindingSetAndDelete(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "1\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	store, err := NewBindingStore(filepath.Join(t.TempDir(), "git_bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Set("acme", dir, "ui")
	if err != nil {
		t.Fatalf("绑定失败: %v", err)
	}
	if item.RepoRoot == "" || item.Origin != "ui" {
		t.Fatalf("绑定记录不完整: %+v", item)
	}
	if store.Get("acme") != item.Path {
		t.Fatalf("Get 应返回绑定路径: %q", store.Get("acme"))
	}
	if err := store.Delete("acme"); err != nil {
		t.Fatal(err)
	}
	if store.Get("acme") != "" {
		t.Fatal("解绑后不应再有记录")
	}
}

// TestBindingRejectsNonRepo 指向非仓库的绑定必须被拒绝，避免首页出现假数据。
func TestBindingRejectsNonRepo(t *testing.T) {
	store, err := NewBindingStore(filepath.Join(t.TempDir(), "git_bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set("acme", t.TempDir(), "ui"); err == nil {
		t.Fatal("非仓库路径应被拒绝")
	}
	if _, err := store.Set("acme", filepath.Join(t.TempDir(), "nope"), "ui"); err == nil {
		t.Fatal("不存在的路径应被拒绝")
	}
	if store.Get("acme") != "" {
		t.Fatal("失败的绑定不应留下记录")
	}
}

// TestBindingPersistsAcrossReload 重启后绑定要还在（首页统计依赖它）。
func TestBindingPersistsAcrossReload(t *testing.T) {
	dir := repo(t)
	path := filepath.Join(t.TempDir(), "git_bindings.json")
	store, err := NewBindingStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set("acme", dir, "ui"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewBindingStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Get("acme") == "" {
		t.Fatal("重新加载后绑定丢失")
	}
	if len(reloaded.All()) != 1 {
		t.Fatalf("绑定数量不符: %+v", reloaded.All())
	}
}

// TestBindingSeedKeepsExisting 配置种子只补空缺，不覆盖 UI 上手工设置的绑定。
func TestBindingSeedKeepsExisting(t *testing.T) {
	dir := repo(t)
	other := repo(t)
	store, err := NewBindingStore(filepath.Join(t.TempDir(), "git_bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set("acme", dir, "ui"); err != nil {
		t.Fatal(err)
	}
	if err := store.Seed("acme", other); err != nil {
		t.Fatal(err)
	}
	if store.Get("acme") != dir {
		t.Fatalf("已有绑定被覆盖: %q", store.Get("acme"))
	}
}
