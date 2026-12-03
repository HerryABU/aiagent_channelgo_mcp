package project

// CheckIssue 描述一条隔离自检发现的问题。
type CheckIssue struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

// CheckRecords 检查业务记录是否都带有 project_id（字段隔离形态）。
func CheckRecords(records []map[string]any) []CheckIssue {
	var issues []CheckIssue
	for i, rec := range records {
		v, ok := rec["project_id"]
		if !ok || v == nil || v == "" {
			issues = append(issues, CheckIssue{"MISSING_PROJECT_ID", recordName(i, rec), "业务记录缺少 project_id"})
		}
	}
	return issues
}

func recordName(i int, rec map[string]any) string {
	if v, ok := rec["id"]; ok && v != "" {
		return toString(v)
	}
	return "#" + itoa(i)
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
