package api

import (
	"aiagent_channelgo_mcp/internal/project"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func changeDigest(action string, parts ...string) string {
	sum := sha256.Sum256([]byte(action + "|" + strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func (s *Server) consumeTicket(r *http.Request, action, identifier, digest string) error {
	var body struct {
		TicketID string `json:"ticket_id"`
	}
	_ = json.Unmarshal(bodyBytes(r), &body)
	if body.TicketID == "" {
		return &project.Error{Code: "CHANGE_TICKET_REQUIRED", Message: "请先调用 prepare 完成前置检查"}
	}
	return s.changeTickets.Consume(body.TicketID, action, identifier, digest)
}

func (s *Server) prepareProjectChange(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") {
		return
	}
	var req struct {
		Action     string   `json:"action"`
		Identifier string   `json:"identifier"`
		Folder     string   `json:"folder"`
		Name       string   `json:"name"`
		Aliases    []string `json:"aliases"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	var digest string
	switch req.Action {
	case "create":
		digest = changeDigest("create", req.Folder, req.Name, strings.Join(req.Aliases, ","))
	case "rename":
		digest = changeDigest("rename", req.Identifier, req.Name)
	case "aliases":
		digest = changeDigest("aliases", req.Identifier, strings.Join(req.Aliases, ","))
	case "delete":
		digest = changeDigest("delete", req.Identifier)
	case "folder":
		digest = changeDigest("folder", req.Identifier, req.Folder)
	default:
		bad(w, trace, http.StatusBadRequest, "CHANGE_ACTION_INVALID", "未知的项目变更动作", nil)
		return
	}
	major := req.Action == "delete" || req.Action == "folder"
	ticket := s.changeTickets.Issue(req.Action, req.Identifier, digest, major)
	ok(w, trace, map[string]any{
		"ticket": ticket, "major": major,
		"warning": "重大变更需单独确认；票据一次性有效，禁止重复设置",
	})
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	ok(w, trace, map[string]any{
		"current": "default", "items": s.projectReg.List(),
		"isolation": "字段隔离", "max_old_names": project.MaxOldNames,
	})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		TicketID string   `json:"ticket_id"`
		Folder   string   `json:"folder"`
		Name     string   `json:"name"`
		Aliases  []string `json:"aliases"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.consumeTicket(r, "create", req.Folder, changeDigest("create", req.Folder, req.Name, strings.Join(req.Aliases, ","))); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	p, err := s.projectReg.Create(req.Folder, req.Name, req.Aliases)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.create", map[string]any{"folder": p.Folder, "name": p.Name})
	ok(w, trace, p)
}

func (s *Server) renameProject(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		TicketID   string `json:"ticket_id"`
		Identifier string `json:"identifier"`
		Name       string `json:"name"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.consumeTicket(r, "rename", req.Identifier, changeDigest("rename", req.Identifier, req.Name)); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	p, err := s.projectReg.Rename(req.Identifier, req.Name)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.rename", map[string]any{"folder": p.Folder, "name": p.Name, "old_names": p.OldNames})
	ok(w, trace, p)
}

func (s *Server) setProjectAliases(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		TicketID   string   `json:"ticket_id"`
		Identifier string   `json:"identifier"`
		Aliases    []string `json:"aliases"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.consumeTicket(r, "aliases", req.Identifier, changeDigest("aliases", req.Identifier, strings.Join(req.Aliases, ","))); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	p, err := s.projectReg.SetAliases(req.Identifier, req.Aliases)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.aliases", map[string]any{"folder": p.Folder, "aliases": p.Aliases})
	ok(w, trace, p)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		TicketID   string `json:"ticket_id"`
		Identifier string `json:"identifier"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.consumeTicket(r, "delete", req.Identifier, changeDigest("delete", req.Identifier)); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	p, err := s.projectReg.Delete(req.Identifier)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	if err := s.archiveProjectData(p.Folder); err != nil {
		bad(w, trace, http.StatusInternalServerError, "PROJECT_ARCHIVE_FAILED", err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.delete", map[string]any{"folder": p.Folder, "deleted_at": p.DeletedAt})
	ok(w, trace, p)
}

func (s *Server) changeProjectFolder(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		TicketID     string `json:"ticket_id"`
		Identifier   string `json:"identifier"`
		Folder       string `json:"folder"`
		Reason       string `json:"reason"`
		MajorConfirm string `json:"major_confirm"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.consumeTicket(r, "folder", req.Identifier, changeDigest("folder", req.Identifier, req.Folder)); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	if req.MajorConfirm != "重大变更" || req.Reason == "" {
		bad(w, trace, http.StatusBadRequest, "MAJOR_CHANGE_CONFIRM_REQUIRED", "文件夹变更属重大变更，需填写原因并输入「重大变更」", nil)
		return
	}
	before, _, err := s.projectReg.ResolveIdentifier(req.Identifier)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	oldFolder := before.Folder
	p, err := s.projectReg.ChangeFolder(req.Identifier, req.Folder)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	if err := s.store.MoveProject(oldFolder, p.Folder); err != nil {
		bad(w, trace, http.StatusInternalServerError, "PROJECT_MIGRATION_FAILED", err.Error(), nil)
		return
	}
	if err := s.mem.MoveProject(oldFolder, p.Folder); err != nil {
		bad(w, trace, http.StatusInternalServerError, "PROJECT_MIGRATION_FAILED", err.Error(), nil)
		return
	}
	if err := s.rooms.MoveProject(oldFolder, p.Folder); err != nil {
		bad(w, trace, http.StatusInternalServerError, "PROJECT_MIGRATION_FAILED", err.Error(), nil)
		return
	}
	if err := s.keys.ReplaceProject(oldFolder, p.Folder); err != nil {
		bad(w, trace, http.StatusInternalServerError, "PROJECT_MIGRATION_FAILED", err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.folder", map[string]any{
		"from": oldFolder, "to": p.Folder, "reason": req.Reason, "major": true,
	})
	ok(w, trace, p)
}

func (s *Server) archiveProjectData(folder string) error {
	stamp := time.Now().UTC().Format("20060102150405")
	trash := filepath.Join(s.cfg.DataDir, "trash", folder+"-"+stamp)
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return err
	}
	pairs := [][2]string{
		{filepath.Join(s.cfg.Abs("messages"), folder), filepath.Join(trash, "messages")},
		{filepath.Join(s.cfg.PubcodexDir, folder), filepath.Join(trash, "pubcodex")},
	}
	for _, pair := range pairs {
		if _, err := os.Stat(pair[0]); err == nil {
			if err := os.Rename(pair[0], pair[1]); err != nil {
				return fmt.Errorf("归档 %s 失败: %w", pair[0], err)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
