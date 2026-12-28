package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"rimgo/internal/rimworld"
)

// handlePreview 返回某个已扫描模组的 About/Preview.png 缩略图。
// 只允许返回扫描结果中记录、且位于已配置游戏/模组目录内的 PNG 文件。
func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	pkg := r.URL.Query().Get("packageId")
	if pkg == "" {
		writeError(w, newAPIError(http.StatusBadRequest, "missing_package_id", "缺少 packageId", ""))
		return
	}
	s.mu.RLock()
	mods := s.scanResultModsLocked()
	roots := s.allowedRootsLocked()
	s.mu.RUnlock()

	key := rimworld.NormalizeID(pkg)
	var found *rimworld.Mod
	for _, m := range mods {
		if m == nil || rimworld.NormalizeID(m.PackageID) != key {
			continue
		}
		// 同 packageId 多副本时优先带缩略图的那份
		if found == nil || found.PreviewPath == "" {
			found = m
		}
	}
	if found == nil || found.PreviewPath == "" {
		writeError(w, newAPIError(http.StatusNotFound, "preview_not_found", "该模组没有 Preview.png", pkg))
		return
	}
	path := filepath.Clean(found.PreviewPath)
	// 解析符号链接，防止通过链到模组目录之外读取其他文件。
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	} else {
		writeError(w, newAPIError(http.StatusNotFound, "preview_not_found", "缩略图文件不存在", path))
		return
	}
	if !withinRoots(path, roots) {
		writeError(w, newAPIError(http.StatusForbidden, "preview_forbidden", "缩略图路径不在已配置的模组目录内", path))
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		writeError(w, newAPIError(http.StatusForbidden, "preview_forbidden", "只允许读取 PNG 缩略图", path))
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, newAPIError(http.StatusNotFound, "preview_not_found", "缩略图文件不存在", path))
		return
	}
	if info.Size() > 16<<20 {
		writeError(w, newAPIError(http.StatusRequestEntityTooLarge, "preview_too_large", "缩略图文件过大", path))
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeError(w, newAPIError(http.StatusInternalServerError, "preview_read_failed", "读取缩略图失败", err.Error()))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", itoa(len(data)))
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(data)
}

func (s *Server) allowedRootsLocked() []string {
	var roots []string
	cfg := s.config
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		abs, err := filepath.Abs(filepath.Clean(p))
		if err != nil {
			abs = filepath.Clean(p)
		}
		roots = append(roots, abs)
	}
	add(cfg.Paths.GameDir)
	add(cfg.Paths.LocalModsDir)
	for _, d := range cfg.WorkshopDirs {
		add(d)
	}
	if s.probe != nil {
		for _, g := range s.probe.GameDirs {
			add(g.Path)
		}
		add(s.probe.Chosen.LocalModsDir)
		for _, ws := range s.probe.WorkshopDirs {
			add(ws.Path)
		}
	}
	return roots
}

// withinRoots 判断路径是否在任一允许的根目录之下（含根本身）。
func withinRoots(path string, roots []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	for _, root := range roots {
		root = filepath.Clean(root)
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		if root == "" || root == "." {
			continue
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}
