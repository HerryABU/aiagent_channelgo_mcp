package identity

// ReplaceProject 在文件夹重大变更后更新 key 的授权项目集合。
func (r *Registry) ReplaceProject(oldFolder, newFolder string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.keys {
		for i, p := range rec.Projects {
			if p == oldFolder {
				rec.Projects[i] = newFolder
			}
		}
	}
	return r.persistLocked()
}
