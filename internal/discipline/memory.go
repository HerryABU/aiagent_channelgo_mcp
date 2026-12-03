package discipline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type memoryIndex struct {
	AllowedFiles    []string `json:"allowed_files"`
	MaxFactsPerFile int      `json:"max_facts_per_file"`
}

type memoryEntry struct {
	ProjectID string `json:"project_id"`
	File      string `json:"file"`
	Facts     []struct {
		ID        string `json:"id"`
		Version   int    `json:"version"`
		VendorID  string `json:"vendor_id"`
		AgentName string `json:"agent_name"`
		WrittenAt string `json:"written_at"`
		Commit    string `json:"commit"`
	} `json:"facts"`
}

// CheckMemory 检查公共记忆分片登记、元数据完整性与单文件条目数（CP-13~17 / FR-K4）。
func CheckMemory(root string) []Issue {
	var issues []Issue
	idx := memoryIndex{}
	if b, err := os.ReadFile(filepath.Join(root, "index.json")); err == nil {
		_ = json.Unmarshal(b, &idx)
	}
	allowed := map[string]bool{}
	for _, f := range idx.AllowedFiles {
		allowed[filepath.ToSlash(f)] = true
	}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".json") || strings.HasSuffix(path, "index.json") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var e memoryEntry
		if err := json.Unmarshal(b, &e); err != nil {
			issues = append(issues, Issue{"MEMORY_PARSE_ERROR", filepath.ToSlash(path), "记忆文件无法解析"})
			return nil
		}
		if !allowed[e.File] {
			issues = append(issues, Issue{"MEMORY_FILE_NOT_REGISTERED", e.File, "分片未在 index.json 登记"})
		}
		if idx.MaxFactsPerFile > 0 && len(e.Facts) > idx.MaxFactsPerFile {
			issues = append(issues, Issue{"MEMORY_FILE_TOO_LARGE", e.File, "单分片条目数超限"})
		}
		if e.ProjectID == "" {
			issues = append(issues, Issue{"MEMORY_PROJECT_MISSING", e.File, "分片缺少 project_id"})
		}
		for _, f := range e.Facts {
			if f.Version < 1 || f.VendorID == "" || f.AgentName == "" || f.WrittenAt == "" || f.Commit == "" {
				issues = append(issues, Issue{"MEMORY_METADATA_REQUIRED", e.File + "#" + f.ID, "记忆条目元数据不完整"})
			}
		}
		return nil
	})
	return issues
}
