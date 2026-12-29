package server

import (
	"errors"
	"net/http"
	"path/filepath"

	"rimgo/internal/rimworld"
	"rimgo/internal/store"
)

type modPhysicalRequest struct {
	Disabled                bool     `json:"disabled"`
	Paths                   []string `json:"paths"`
	ConfirmProcessUncertain bool     `json:"confirmProcessUncertain"`
}

// handleModsPhysical 对当前扫描到的本地或工坊模组切换物理禁用状态。
// 官方模块拒绝操作；路径必须在当前扫描结果中，避免任意文件改名。
func (s *Server) handleModsPhysical(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
		return
	}
	var req modPhysicalRequest
	if apiErr := decodeJSON(r, &req); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	paths := cleanPathList(req.Paths)
	if len(paths) == 0 {
		writeError(w, newAPIError(http.StatusBadRequest, "invalid_request", "至少选择一个模组", ""))
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	byPath := map[string]*rimworld.Mod{}
	for _, m := range s.scanResultModsLocked() {
		if m == nil || m.Path == "" {
			continue
		}
		byPath[filepath.Clean(m.Path)] = m
	}
	targets := make([]store.ModDisableTarget, 0, len(paths))
	for _, p := range paths {
		m := byPath[p]
		if m == nil {
			writeError(w, newAPIError(http.StatusBadRequest, "mod_not_found", "模组不在当前扫描结果中", p))
			return
		}
		if m.Source != rimworld.SourceLocal && m.Source != rimworld.SourceSteamWorkshop {
			writeError(w, newAPIError(http.StatusForbidden, "official_mod_protected", "官方模块不支持物理禁用或解除", p))
			return
		}
		targets = append(targets, store.ModDisableTarget{Path: m.Path, PackageID: m.PackageID})
	}

	out, err := store.SetModsDisabled(store.ModDisableRequest{
		Disabled:                req.Disabled,
		Targets:                 targets,
		ConfirmProcessUncertain: req.ConfirmProcessUncertain,
		Process:                 s.Process,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrGameRunning):
			writeError(w, newAPIError(http.StatusConflict, "game_running", "RimWorld 正在运行，请先退出游戏再修改模组文件", ""))
		case errors.Is(err, store.ErrNeedConfirm):
			reason := ""
			var ce *store.ConfirmError
			if errors.As(err, &ce) {
				reason = string(ce.Reason)
			}
			writeJSON(w, http.StatusConflict, map[string]any{
				"code":             "need_confirm",
				"reason":           reason,
				"message":          "需要确认后才能继续",
				"detail":           err.Error(),
				"processUncertain": out.ProcessUncertain,
			})
		default:
			writeError(w, newAPIError(http.StatusInternalServerError, "physical_disable_failed", "修改模组物理禁用状态失败", err.Error()))
		}
		return
	}
	if out.Success > 0 {
		// 改名会改变扫描指纹；重新扫描让页面拿到最新的 disabled 状态。
		s.scanAndLoad()
	}
	writeJSON(w, http.StatusOK, out)
}
