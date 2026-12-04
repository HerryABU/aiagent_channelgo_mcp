package identity

// SetStatus 冻结、恢复或吊销指定 key；吊销后不可恢复。
func (r *Registry) SetStatus(id, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.keys[id]
	if !ok {
		return fail("KEY_NOT_FOUND", "key 不存在")
	}
	if status != "active" && status != "frozen" && status != "revoked" {
		return fail("KEY_STATUS_INVALID", "状态必须是 active/frozen/revoked")
	}
	if rec.Status == status {
		return fail("KEY_NO_CHANGE", "key 状态未变化，禁止重复设置")
	}
	rec.Status = status
	if status == "revoked" {
		rec.RevokedAt = now()
	}
	return r.persistLocked()
}

// Rotate 轮换 key，返回新明文并作废旧明文。
func (r *Registry) Rotate(id string) (string, error) {
	secret, err := randomSecret()
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.keys[id]
	if !ok {
		return "", fail("KEY_NOT_FOUND", "key 不存在")
	}
	delete(r.byHash, rec.SecretHash)
	rec.SecretHash = Hash(secret)
	rec.LastFour = LastFour(secret)
	rec.CreatedAt = now()
	r.byHash[rec.SecretHash] = id
	return secret, r.persistLocked()
}
