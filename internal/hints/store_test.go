package hints

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEmbeddedWithoutDir(t *testing.T) {
	s, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Scenes()) == 0 {
		t.Fatal("嵌入式提示词为空")
	}
	if !strings.Contains(s.Version(), "v0.1.0") {
		t.Fatalf("版本号异常: %s", s.Version())
	}
	if s.Text("commit", "brief") == "" || s.ErrorHint("PROJECT_NO_CHANGE") == "" {
		t.Fatal("嵌入的 brief / errors 未加载")
	}
}

func TestLoadMissingDirFallsBackToEmbedded(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "not-exist"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Scenes()) == 0 {
		t.Fatal("目录不存在时应回退到嵌入式提示词")
	}
}

func TestLoadExternalOverridesEmbedded(t *testing.T) {
	dir := t.TempDir()
	body := `{"version":"v9.9.9","items":{"commit":{"brief":"自定义","full":"自定义全文"}},"errors":{}}`
	if err := os.WriteFile(filepath.Join(dir, "commit.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Text("commit", "brief") != "自定义" {
		t.Fatalf("外部覆盖未生效: %q", s.Text("commit", "brief"))
	}
	if len(s.Scenes()) <= 1 || s.ErrorHint("PROJECT_NO_CHANGE") == "" {
		t.Fatal("外部覆盖不应清除其它嵌入场景")
	}
	if !strings.Contains(s.Version(), "v9.9.9") {
		t.Fatalf("版本号未包含外部版本: %s", s.Version())
	}
}
