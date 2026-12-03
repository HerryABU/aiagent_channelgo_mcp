package memory

import (
	"path/filepath"
	"strings"
)

// ValidateWrite 校验记忆写入的分片、元数据与单文件条目上限（CP-13~17 / FR-M6~M10）。
func ValidateWrite(idx Index, req WriteRequest, current *EntryFile, maxFacts int) error {
	if req.File == "" || req.FactID == "" {
		return fail("MEMORY_FILE_REQUIRED", "file 与 fact_id 必填")
	}
	if !allowedFile(idx, req.File) {
		return fail("MEMORY_FILE_NOT_REGISTERED", "分片文件未在 .pubcodex/index.json 登记")
	}
	if req.VendorID == "" || req.AgentName == "" || req.Commit == "" {
		return fail("MEMORY_METADATA_REQUIRED", "vendor_id / agent_name / commit 必填")
	}
	if req.ExpectedVersion < 0 {
		return fail("MEMORY_VERSION_INVALID", "expected_version 不能为负数")
	}
	if strings.Contains(req.Content, "TODO") || strings.Contains(req.Content, "草稿") {
		return fail("MEMORY_CONSENSUS_REQUIRED", "公共记忆只接收已确认共识，草稿与争议不得写入")
	}
	if current != nil {
		if len(current.Facts) >= maxFacts && !hasFact(current, req.FactID) {
			return fail("MEMORY_FILE_TOO_LARGE", "单文件条目已达上限，请按主题拆分")
		}
		for _, f := range current.Facts {
			if f.Status == "frozen" || f.Status == "pending" {
				return fail("MEMORY_FROZEN", "该文件存在冻结或待裁决条目，禁止直接写入")
			}
		}
	}
	return nil
}

func allowedFile(idx Index, file string) bool {
	for _, allowed := range idx.AllowedFiles {
		if filepath.ToSlash(allowed) == filepath.ToSlash(file) {
			return true
		}
	}
	return false
}

func hasFact(f *EntryFile, id string) bool {
	for _, item := range f.Facts {
		if item.ID == id {
			return true
		}
	}
	return false
}
