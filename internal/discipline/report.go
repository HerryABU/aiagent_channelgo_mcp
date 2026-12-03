// Package discipline 实现协作纪律的程序化校验，只产出报告，不修改业务数据。
package discipline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Issue 是一条纪律问题。
type Issue struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

// Report 是一次完整校验的落盘报告。
type Report struct {
	GeneratedAt string         `json:"generated_at"`
	Summary     map[string]int `json:"summary"`
	Issues      []Issue        `json:"issues"`
	Passed      bool           `json:"passed"`
}

// NewReport 汇总各类校验结果。
func NewReport(groups map[string][]Issue) Report {
	all := []Issue{}
	summary := map[string]int{}
	for name, issues := range groups {
		summary[name] = len(issues)
		all = append(all, issues...)
	}
	return Report{GeneratedAt: time.Now().UTC().Format(time.RFC3339), Summary: summary, Issues: all, Passed: len(all) == 0}
}

// WriteReport 将报告写入指定路径。
func WriteReport(path string, r Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
