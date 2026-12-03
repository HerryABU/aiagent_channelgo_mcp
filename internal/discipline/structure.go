package discipline

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// CheckStructure 检查单文件行数、疑似上帝类与目录裸源码数量（CP-6~12 / FR-K2~K3）。
func CheckStructure(root string, maxLines, maxDirFiles int) []Issue {
	var issues []Issue
	dirCount := map[string]int{}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if !strings.HasSuffix(path, ".go") || skipDir(rel) {
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		dirCount[dir]++
		lines, funcs := countLines(path)
		if maxLines > 0 && lines > maxLines {
			issues = append(issues, Issue{"FILE_TOO_LARGE", filepath.ToSlash(rel), "单文件行数超阈值，必须拆分"})
		}
		if funcs > 12 {
			issues = append(issues, Issue{"SUSPECTED_GOD_CLASS", filepath.ToSlash(rel), "单文件方法过多，疑似上帝类"})
		}
		return nil
	})
	for dir, count := range dirCount {
		if maxDirFiles > 0 && count > maxDirFiles {
			issues = append(issues, Issue{"DIR_TOO_MANY_FILES", dir, "单目录裸源码文件超上限，必须再分层"})
		}
	}
	return issues
}

func skipDir(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts[:len(parts)-1] {
		if p == ".git" || p == "data" || p == "web" || p == "hints" || p == ".pubcodex" {
			return true
		}
	}
	return false
}

func countLines(path string) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	lines, funcs := 0, 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines++
		if strings.HasPrefix(strings.TrimSpace(sc.Text()), "func ") {
			funcs++
		}
	}
	return lines, funcs
}
