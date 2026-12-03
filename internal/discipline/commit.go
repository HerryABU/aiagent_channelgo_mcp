package discipline

import (
	"path/filepath"
	"strings"
)

// CheckCommit 校验提交粒度、功能域跨度与身份 trailer（CP-1~5 / CP-18~19）。
func CheckCommit(message string, files []string, maxFiles int) []Issue {
	var issues []Issue
	if len(files) == 0 {
		return issues
	}
	for _, trailer := range []string{"Vendor-Id:", "Agent-Name:", "Key-Id:"} {
		if !strings.Contains(message, trailer) {
			issues = append(issues, Issue{"COMMIT_IDENTITY_MISSING", trailer, "commit 缺少身份 trailer"})
		}
	}
	if maxFiles > 0 && len(files) > maxFiles {
		issues = append(issues, Issue{"COMMIT_TOO_LARGE", "commit", "单提交文件数超阈值，疑似整仓提交"})
	}
	domains := map[string]bool{}
	for _, f := range files {
		parts := strings.Split(filepath.ToSlash(f), "/")
		if len(parts) > 1 {
			domains[parts[0]] = true
		}
	}
	if len(domains) > 2 {
		domainsList := make([]string, 0, len(domains))
		for d := range domains {
			domainsList = append(domainsList, d)
		}
		issues = append(issues, Issue{"COMMIT_CROSSES_DOMAINS", strings.Join(domainsList, ","), "单提交跨多个功能域，应拆分"})
	}
	if strings.HasPrefix(strings.ToLower(message), "wip") {
		issues = append(issues, Issue{"COMMIT_MESSAGE_VAGUE", "message", "提交说明需写明功能域、原因与下游影响"})
	}
	return issues
}
