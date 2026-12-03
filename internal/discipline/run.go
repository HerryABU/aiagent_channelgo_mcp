package discipline

import (
	"aiagent_channelgo_mcp/internal/config"
	"path/filepath"
)

// Run 执行全部纪律校验并落盘报告；默认阻断由调用方根据 Passed 决定。
func Run(root string, cfg config.Config, files []string, message string) (Report, error) {
	structure := append([]Issue{}, CheckStructure(filepath.Join(root, "internal"), cfg.MaxFileLines, cfg.MaxDirFiles)...)
	structure = append(structure, CheckStructure(filepath.Join(root, "cmd"), cfg.MaxFileLines, cfg.MaxDirFiles)...)
	groups := map[string][]Issue{
		"commit":    CheckCommit(message, files, cfg.MaxCommitFiles),
		"structure": structure,
		"memory":    CheckMemory(cfg.PubcodexDir),
	}
	report := NewReport(groups)
	err := WriteReport(filepath.Join(cfg.DataDir, "discipline-report.json"), report)
	return report, err
}
