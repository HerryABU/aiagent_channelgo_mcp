package project

// Project 是项目的三重标识：物理文件夹、可改名称、可改别名。
// Folder 是存储隔离身份，创建后不变；Name/Aliases 可改，旧标识最多保留 3 个用于兼容与提示。
type Project struct {
	Folder    string   `json:"folder"`
	Name      string   `json:"name"`
	Aliases   []string `json:"aliases"`
	OldNames  []string `json:"old_names"`
	CreatedAt string   `json:"created_at"`
	DeletedAt string   `json:"deleted_at,omitempty"`
}

// MaxOldNames 是改名后保留的旧标识数量上限。
const MaxOldNames = 3

// Notice 描述“用旧名访问、被告知新名”的回执信息。
type Notice struct {
	Used     string   `json:"used"`
	Folder   string   `json:"folder"`
	Current  string   `json:"current"`
	Aliases  []string `json:"aliases"`
	OldNames []string `json:"old_names"`
}

// NoticeOf 在调用方使用旧标识时生成“请改用新名称”的回执；否则返回 nil。
func NoticeOf(p *Project, used string, oldUsed bool) *Notice {
	if !oldUsed {
		return nil
	}
	return &Notice{Used: used, Folder: p.Folder, Current: p.Name, Aliases: p.Aliases, OldNames: p.OldNames}
}
