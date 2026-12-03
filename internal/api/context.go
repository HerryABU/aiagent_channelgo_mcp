package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type ctxKey int

const (
	ctxKeyRecord ctxKey = iota
	ctxKeyProject
	ctxKeyTriple
	ctxKeySwitch
	ctxKeyBody
	ctxKeyTrace
	ctxKeyRole
	ctxKeyOperator
	ctxKeyProjectInfo
	ctxKeyOldProject
)

func readBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	return b
}

func bodyBytes(r *http.Request) []byte {
	v, _ := r.Context().Value(ctxKeyBody).([]byte)
	return v
}

func bodyProject(body []byte) string {
	var v struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(body, &v)
	return v.ProjectID
}

func remoteIP(r *http.Request) string {
	host, _, found := strings.Cut(r.RemoteAddr, ":")
	if !found {
		return r.RemoteAddr
	}
	return host
}

func newTrace() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return time.Now().UTC().Format("20060102150405")
	}
	return hex.EncodeToString(b)
}

func requireRole(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	role, _ := r.Context().Value(ctxKeyRole).(string)
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	bad(w, trace, http.StatusForbidden, "ROLE_FORBIDDEN", "当前角色无权执行该操作，需要 "+strings.Join(allowed, "/"), nil)
	return false
}

func requireConfirm(r *http.Request) bool {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	_ = json.Unmarshal(bodyBytes(r), &v)
	return v.Confirm
}

func requireConfirmWrite(w http.ResponseWriter, r *http.Request) bool {
	if requireConfirm(r) {
		return true
	}
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	bad(w, trace, http.StatusBadRequest, "CONFIRM_REQUIRED", "写操作需显式二次确认 confirm:true", nil)
	return false
}
