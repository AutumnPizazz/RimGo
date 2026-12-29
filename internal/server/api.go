package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	stdsort "sort"
	"strings"
	"time"

	"rimgo/internal/rimworld"
	"rimgo/internal/scan"
	"rimgo/internal/sort"
	"rimgo/internal/store"
)

// pathsView 是返回给前端的状态路径视图。
type pathsView struct {
	GameDir      string            `json:"gameDir"`
	LocalModsDir string            `json:"localModsDir"`
	WorkshopDirs []string          `json:"workshopDirs"`
	UserDataDir  string            `json:"userDataDir"`
	GameVersion  string            `json:"gameVersion"`
	Sources      map[string]string `json:"sources"`
	Manual       map[string]bool   `json:"manual"`
}

func (s *Server) pathsViewLocked() pathsView {
	cfg := s.config
	v := pathsView{
		GameDir:      cfg.Paths.GameDir,
		LocalModsDir: cfg.Paths.LocalModsDir,
		WorkshopDirs: append([]string(nil), cfg.WorkshopDirs...),
		UserDataDir:  cfg.Paths.UserDataDir,
		Sources:      map[string]string{},
		Manual:       map[string]bool{},
	}
	if s.probe != nil {
		v.GameVersion = s.probe.Chosen.GameVersion
	}
	if s.config.PathSources != nil {
		for k, val := range s.config.PathSources {
			v.Sources[k] = val
		}
	}
	for k, val := range s.config.ManualPaths {
		if val {
			v.Manual[k] = true
		}
	}
	return v
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	resp := map[string]any{
		"firstRunDone":    s.config.FirstRunDone,
		"language":        s.config.Language,
		"paths":           s.pathsViewLocked(),
		"activeMods":      s.activeMods,
		"configMissing":   s.configMissing,
		"configError":     s.modsConfigErr,
		"gameVersion":     s.configVersionLocked(),
		"knownExpansions": s.knownExpansions,
		"modsCount":       len(s.scanResultModsLocked()),
		"backupsToKeep":   s.config.BackupsToKeep,
		"communityRules": map[string]any{
			"enabled":      s.config.CommunityRulesEnabled,
			"disabledMods": s.config.DisabledCommunityMods,
		},
		"ruleSourcePriority": s.config.RuleSourcePriority,
		"notes":              s.probeNotesLocked(),
		"probe":              s.probeCandidatesLocked(),
		"dataDir":            s.app.DataDir,
		"lastProfile":        s.config.LastProfile,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) configVersionLocked() string {
	if s.probe != nil && s.probe.Chosen.GameVersion != "" {
		return s.probe.Chosen.GameVersion
	}
	return s.modsConfigVer
}

func (s *Server) scanResultModsLocked() []*rimworld.Mod {
	if s.scanRes == nil {
		return nil
	}
	return s.scanRes.Mods
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runProbeLocked()
	// 重新探测不覆盖用户手动填写的路径，也不在这里持久化（首次启动确认时才写入配置）。
	s.mergeProbeResultsLocked()
	s.applyPathsToChosen()
	s.scanAndLoad()
	writeJSON(w, http.StatusOK, s.probeViewLocked())
}

// mergeProbeResultsLocked 把原始探测结果写入自动路径，手动修改过的路径保持优先。
func (s *Server) mergeProbeResultsLocked() {
	if s.probe == nil {
		return
	}
	cfg := s.config
	detected := s.probeDetected
	setSource := func(key, path, detail string) {
		if path != "" && cfg.PathSources != nil {
			cfg.PathSources[key] = detail
		}
	}
	if !cfg.ManualPaths["gameDir"] && detected.GameDir != "" {
		cfg.Paths.GameDir = detected.GameDir
		for _, g := range s.probe.GameDirs {
			if g.Path == detected.GameDir {
				setSource("gameDir", g.Path, g.Detail)
				break
			}
		}
	}
	if !cfg.ManualPaths["localModsDir"] && detected.LocalModsDir != "" {
		cfg.Paths.LocalModsDir = detected.LocalModsDir
		for _, lm := range s.probe.LocalModDirs {
			if lm.Path == detected.LocalModsDir {
				setSource("localModsDir", lm.Path, lm.Detail)
			}
		}
	}
	if !cfg.ManualPaths["userDataDir"] && detected.UserDataDir != "" {
		cfg.Paths.UserDataDir = detected.UserDataDir
		for _, ud := range s.probe.UserDataDirs {
			if ud.Path == detected.UserDataDir {
				setSource("userDataDir", ud.Path, ud.Detail)
				break
			}
		}
	}
	if !cfg.ManualPaths["workshopDirs"] {
		cfg.WorkshopDirs = append([]string(nil), detected.WorkshopDirs...)
		if len(detected.WorkshopDirs) > 0 && cfg.PathSources != nil {
			for _, ws := range s.probe.WorkshopDirs {
				if ws.Path == detected.WorkshopDirs[0] {
					cfg.PathSources["workshopDirs"] = ws.Detail
					break
				}
			}
		}
	}
}

func (s *Server) probeViewLocked() map[string]any {
	pv := pathsView{
		GameDir:      s.config.Paths.GameDir,
		LocalModsDir: s.config.Paths.LocalModsDir,
		WorkshopDirs: append([]string(nil), s.config.WorkshopDirs...),
		UserDataDir:  s.config.Paths.UserDataDir,
		Sources:      map[string]string{},
		Manual:       map[string]bool{},
	}
	if s.probe != nil {
		pv.GameVersion = s.probe.Chosen.GameVersion
		return map[string]any{
			"paths": pv,
			"probe": s.probe,
		}
	}
	return map[string]any{"paths": pv}
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.RLock()
		defer s.mu.RUnlock()
		writeJSON(w, http.StatusOK, s.config)
	default:
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
	}
}

type configRequest struct {
	FirstRunDone          *bool              `json:"firstRunDone"`
	Language              *string            `json:"language"`
	Paths                 *store.PathsConfig `json:"paths"`
	WorkshopDirs          *[]string          `json:"workshopDirs"`
	Manual                map[string]bool    `json:"manual"`
	Probe                 *bool              `json:"probe"`
	CommunityRulesEnabled *bool              `json:"communityRulesEnabled"`
	DisabledCommunityMods *[]string          `json:"disabledCommunityMods"`
	RuleSourcePriority    *[]string          `json:"ruleSourcePriority"`
	BackupsToKeep         *int               `json:"backupsToKeep"`
}

func (s *Server) handleConfigUpdate(w http.ResponseWriter, r *http.Request) {
	var req configRequest
	if apiErr := decodeJSON(r, &req); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.config
	repair := false
	pathsTouched := false
	if req.Probe != nil && *req.Probe {
		s.runProbeLocked()
		s.mergeProbeResultsLocked()
		repair = true
		pathsTouched = true
	}
	if req.Paths != nil {
		pathsTouched = true
		setPath := func(key string, dst *string, val string) {
			if val == "" {
				return
			}
			clean := filepath.Clean(val)
			if clean != *dst {
				*dst = clean
				repair = true
			}
			cfg.ManualPaths[key] = true
		}
		setPath("gameDir", &cfg.Paths.GameDir, req.Paths.GameDir)
		setPath("localModsDir", &cfg.Paths.LocalModsDir, req.Paths.LocalModsDir)
		setPath("userDataDir", &cfg.Paths.UserDataDir, req.Paths.UserDataDir)
	}
	if req.WorkshopDirs != nil {
		pathsTouched = true
		cfg.WorkshopDirs = cleanPathList(*req.WorkshopDirs)
		cfg.ManualPaths["workshopDirs"] = true
		repair = true
	}
	for k, val := range req.Manual {
		pathsTouched = true
		if val {
			if !cfg.ManualPaths[k] {
				cfg.ManualPaths[k] = true
				repair = true
			}
		} else if cfg.ManualPaths[k] {
			delete(cfg.ManualPaths, k)
			repair = true
		}
	}
	// 路径或手动标记变化后，先把自动字段恢复为原始探测值，再持久化配置并扫描。
	if pathsTouched && s.probe != nil {
		s.mergeProbeResultsLocked()
		s.applyPathsToChosen()
	}
	if req.Language != nil && *req.Language != "" {
		cfg.Language = *req.Language
	}
	if req.FirstRunDone != nil {
		cfg.FirstRunDone = *req.FirstRunDone
	}
	if req.CommunityRulesEnabled != nil {
		cfg.CommunityRulesEnabled = *req.CommunityRulesEnabled
	}
	if req.DisabledCommunityMods != nil {
		cfg.DisabledCommunityMods = lowerList(*req.DisabledCommunityMods)
	}
	if req.RuleSourcePriority != nil {
		cfg.RuleSourcePriority = append([]string(nil), (*req.RuleSourcePriority)...)
	}
	if req.BackupsToKeep != nil && *req.BackupsToKeep > 0 {
		cfg.BackupsToKeep = *req.BackupsToKeep
	}
	if err := store.SaveConfig(s.app.ConfigFile(), cfg); err != nil {
		writeError(w, newAPIError(http.StatusInternalServerError, "config_save_failed", "保存配置失败", err.Error()))
		return
	}
	if repair {
		s.scanAndLoad()
	}
	writeJSON(w, http.StatusOK, s.config)
}

func cleanPathList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range in {
		p = filepath.Clean(strings.TrimSpace(p))
		if p == "" || p == "." || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func lowerList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func (s *Server) handleMods(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	mods := s.scanResultModsLocked()
	_, missing := rimworld.ResolveActive(mods, s.activeMods)
	// 展示副本也复用领域层选择规则；前端根据草稿 ID 是否带 _steam 选路径，
	// 不自行实现另一套来源优先级，也不允许通过查看详情切换实际副本。
	preferredCopies := map[string]map[string]string{}
	for key, copies := range rimworld.IndexMods(mods) {
		preferredCopies[key] = map[string]string{
			"bare":  rimworld.SelectModCopy(copies, false).Path,
			"steam": rimworld.SelectModCopy(copies, true).Path,
		}
	}
	activeSet := map[string]bool{}
	for _, id := range s.activeMods {
		activeSet[rimworld.NormalizeID(id)] = true
	}
	userRules, community, settings := s.rulesLocked()
	col := &sort.Collector{Mods: mods, Active: s.activeMods, Community: community, User: userRules, Settings: settings}
	effective := col.Collect()
	type modView struct {
		*rimworld.Mod
		Active              bool                `json:"active"`
		Rules               *sort.ResolvedRules `json:"rules,omitempty"`
		CommunityDisabled   bool                `json:"communityDisabled"`
		CommunityRuleExists bool                `json:"communityRuleExists"`
	}
	disabledCommunity := map[string]bool{}
	for _, id := range s.config.DisabledCommunityMods {
		disabledCommunity[strings.ToLower(id)] = true
	}
	// 聚合每个模组涉及的规则：既包括该模组作为起点的边，也包括作为终点的边，
	// 以及它自身的置顶/置底路由。
	involved := map[string]*sort.ResolvedRules{}
	for _, key := range allRuleKeys(effective) {
		rr := effective[key]
		if rr == nil {
			continue
		}
		for _, edge := range rr.Order {
			for _, involvedKey := range []string{edge.From, edge.To} {
				agg := involved[involvedKey]
				if agg == nil {
					agg = &sort.ResolvedRules{}
					involved[involvedKey] = agg
				}
				agg.Order = append(agg.Order, edge)
			}
		}
	}
	for key, rr := range effective {
		if rr == nil || (!rr.Top && !rr.Bottom) {
			continue
		}
		agg := involved[key]
		if agg == nil {
			agg = &sort.ResolvedRules{}
			involved[key] = agg
		}
		agg.Top, agg.TopRule = rr.Top, rr.TopRule
		agg.Bottom, agg.BottomRule = rr.Bottom, rr.BottomRule
	}
	views := make([]modView, 0, len(mods))
	for _, m := range mods {
		key := rimworld.NormalizeID(m.PackageID)
		v := modView{Mod: m, Active: activeSet[key], Rules: involved[key], CommunityDisabled: disabledCommunity[key]}
		if community != nil && community.Rules[key] != nil {
			v.CommunityRuleExists = true
		}
		views = append(views, v)
	}
	if missing == nil {
		missing = []string{}
	}
	notes := scanNotes(s.scanRes)
	if notes == nil {
		notes = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mods":            views,
		"missing":         missing,
		"notes":           notes,
		"preferredCopies": preferredCopies,
	})
}

func scanNotes(res *scan.ScanResult) []string {
	if res == nil {
		return nil
	}
	return res.Notes
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanAndLoad()
	writeJSON(w, http.StatusOK, map[string]any{
		"modsCount":       len(s.scanResultModsLocked()),
		"activeMods":      s.activeMods,
		"configMissing":   s.configMissing,
		"configError":     s.modsConfigErr,
		"knownExpansions": s.knownExpansions,
	})
}

func (s *Server) handleActive(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"activeMods":      s.activeMods,
		"configMissing":   s.configMissing,
		"configError":     s.modsConfigErr,
		"gameVersion":     s.configVersionLocked(),
		"knownExpansions": s.knownExpansions,
	})
}

func (s *Server) diagnosticsForLocked(active []string) []rimworld.Diagnostic {
	mods := s.scanResultModsLocked()
	userRules, community, settings := s.rulesLocked()
	diags := rimworld.DiagnoseStatic(active, mods)
	orderDiags := sort.DiagnoseOrder(active, mods, community, userRules, settings)
	diags = append(diags, orderDiags...)
	rimworld.SortDiagnostics(diags)
	return diags
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	active := s.activeMods
	if r.Method == http.MethodPost {
		var req struct {
			Active []string `json:"activeMods"`
		}
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		active = req.Active
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	diags := s.diagnosticsForLocked(active)
	type diagView struct {
		rimworld.Diagnostic
		Suggestion  string   `json:"suggestion,omitempty"`
		SuggestMods []string `json:"suggestMods,omitempty"`
	}
	views := make([]diagView, 0, len(diags))
	for _, d := range diags {
		v := diagView{Diagnostic: d}
		switch d.Code {
		case "missing_dependency":
			v.Suggestion = "启用缺失的依赖模组"
			for _, m := range d.Mods {
				_ = m
			}
			// 从缺失的依赖 ID 中提取候选（Detail 中逗号分隔）
			if d.Detail != "" {
				for _, id := range strings.Split(d.Detail, ",") {
					id = strings.TrimSpace(id)
					if id != "" {
						v.SuggestMods = append(v.SuggestMods, id)
					}
				}
			}
		case "incompatible":
			v.Suggestion = "停用其中一个模组"
		case "load_order_violation", "unresolvable_order":
			v.Suggestion = "应用推荐顺序"
		case "missing_mod":
			v.Suggestion = "查找并重新安装该模组，或从启用列表移除"
		case "unparseable_mod":
			v.Suggestion = "检查 About.xml 内容"
		case "duplicate_package_id":
			v.Suggestion = "停用多余的副本"
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"diagnostics": views})
}

func (s *Server) handleSort(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Active []string `json:"activeMods"`
	}
	if apiErr := decodeJSON(r, &req); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	active := req.Active
	if active == nil {
		active = s.activeMods
	}
	mods := s.scanResultModsLocked()
	userRules, community, settings := s.rulesLocked()
	opts := []sort.Option{}
	if community != nil {
		opts = append(opts, sort.WithCommunityRules(community))
	}
	if userRules != nil {
		opts = append(opts, sort.WithUserRules(userRules))
	}
	res := sort.SortWithOptions(active, mods, settings, opts...)
	modName := map[string]string{}
	for _, m := range mods {
		if m != nil && m.Name != "" {
			modName[rimworld.NormalizeID(m.PackageID)] = m.Name
		}
	}
	// before/after 都保留启用列表中的原始写法（含大小写和 _steam 后缀）。
	var before []string
	seen := map[string]bool{}
	for _, raw := range active {
		raw = strings.TrimSpace(raw)
		key := rimworld.NormalizeID(raw)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		before = append(before, raw)
	}
	normalizeAll := func(list []string) []string {
		out := make([]string, len(list))
		for i, id := range list {
			out[i] = rimworld.NormalizeID(id)
		}
		return out
	}
	if res.Unresolved == nil {
		res.Unresolved = []sort.UnresolvedEdge{}
	}
	if res.Cycles == nil {
		res.Cycles = []sort.CycleInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"before":     before,
		"after":      res.Order,
		"changed":    !equalStrings(normalizeAll(before), normalizeAll(res.Order)),
		"unresolved": res.Unresolved,
		"cycles":     res.Cycles,
		"tiers":      res.AppliedTiers,
		"names":      modName,
	})
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type diagnosticsConfirmError struct {
	diagnostics []rimworld.Diagnostic
}

func (e *diagnosticsConfirmError) Error() string {
	return fmt.Sprintf("当前列表存在 %d 个诊断错误", len(e.diagnostics))
}

// diagnosticsValidatorLocked 由存储层在预检查完成后、备份前调用，调用期间仍持有服务锁。
func (s *Server) diagnosticsValidatorLocked(active []string, confirmed bool) func() error {
	if confirmed {
		return nil
	}
	return func() error {
		if diags := s.errorDiagnosticsLocked(active); len(diags) > 0 {
			return &diagnosticsConfirmError{diagnostics: diags}
		}
		return nil
	}
}

type saveRequestPayload struct {
	Active                  []string `json:"activeMods"`
	ConfirmOfficial         bool     `json:"confirmOfficial"`
	ConfirmProcessUncertain bool     `json:"confirmProcessUncertain"`
	ConfirmCreate           bool     `json:"confirmCreate"`
	// ConfirmDiagnosticsError 表示用户已看过草稿存在的诊断错误，仍要写入。
	ConfirmDiagnosticsError bool   `json:"confirmDiagnosticsError"`
	Reason                  string `json:"reason"`
}

func (s *Server) saveReqLocked(p saveRequestPayload) store.SaveRequest {
	userData := s.config.Paths.UserDataDir
	gameVersion := s.configVersionLocked()
	return store.SaveRequest{
		App:                     s.app,
		ModsConfigPath:          store.ModsConfigPath(userData),
		GameVersion:             gameVersion,
		Active:                  p.Active,
		KnownExpansions:         officialExpansionIDs(s.scanResultModsLocked(), s.knownExpansions),
		Mods:                    s.scanResultModsLocked(),
		Reason:                  p.Reason,
		ConfirmOfficial:         p.ConfirmOfficial || p.ConfirmCreate,
		ConfirmProcessUncertain: p.ConfirmProcessUncertain,
		KeepBackups:             s.config.BackupsToKeep,
		Process:                 s.Process,
		ValidateActive:          s.diagnosticsValidatorLocked(p.Active, p.ConfirmDiagnosticsError),
	}
}

// officialExpansionIDs 返回探测到的官方 DLC（不含 Core），用于新建 ModsConfig.xml。
func officialExpansionIDs(mods []*rimworld.Mod, fallback []string) []string {
	var out []string
	for _, m := range mods {
		if m == nil || m.Source != rimworld.SourceLudeon || m.PackageID == "" {
			continue
		}
		if rimworld.NormalizeID(m.PackageID) == "ludeon.rimworld" {
			continue
		}
		out = append(out, rimworld.NormalizeID(m.PackageID))
	}
	stdsort.Strings(out)
	if len(out) == 0 {
		return append([]string(nil), fallback...)
	}
	return out
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	var p saveRequestPayload
	if apiErr := decodeJSON(r, &p); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config.Paths.UserDataDir == "" {
		writeError(w, newAPIError(http.StatusConflict, "paths_not_configured", "尚未确定用户数据目录，无法写入 ModsConfig.xml", "请先在设置页填写用户数据目录"))
		return
	}
	req := s.saveReqLocked(p)
	out, err := store.SaveModsConfig(req)
	if err != nil {
		s.writeSaveError(w, err, out)
		return
	}
	// 更新内存中的启用列表
	s.activeMods = append([]string(nil), p.Active...)
	// 重新读取以保留原大小写
	if mc, rerr := rimworld.ReadModsConfig(req.ModsConfigPath); rerr == nil {
		s.activeMods = append([]string(nil), mc.ActiveMods...)
		s.modsConfigVer = mc.Version
		s.knownExpansions = append([]string(nil), mc.KnownExpansions...)
		s.configMissing = false
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":         true,
		"backup":        out.Backup,
		"officialCheck": out.OfficialCheck,
		"activeMods":    s.activeMods,
	})
}

func (s *Server) writeSaveError(w http.ResponseWriter, err error, out *store.SaveOutcome) {
	status, payload := saveErrorResponse(err, out)
	writeJSON(w, status, payload)
}

// saveErrorResponse 把保存/恢复错误转成统一的 HTTP 状态码与响应体。
func saveErrorResponse(err error, out *store.SaveOutcome) (int, map[string]any) {
	var diagErr *diagnosticsConfirmError
	switch {
	case errors.As(err, &diagErr):
		return http.StatusConflict, map[string]any{
			"code": "need_confirm", "reason": "diagnostics_error", "message": "需要确认后才能继续",
			"detail": diagErr.Error(), "diagnostics": diagErr.diagnostics,
		}
	case errors.Is(err, store.ErrGameRunning):
		return http.StatusConflict, map[string]any{
			"code": "game_running", "message": err.Error(),
		}
	case errors.Is(err, store.ErrNeedConfirm):
		reason := ""
		var ce *store.ConfirmError
		if errors.As(err, &ce) {
			reason = string(ce.Reason)
		}
		payload := map[string]any{
			"code":    "need_confirm",
			"reason":  reason,
			"message": "需要确认后才能继续",
			"detail":  err.Error(),
		}
		if out != nil {
			payload["officialCheck"] = out.OfficialCheck
			payload["processUncertain"] = out.ProcessUncertain
		}
		return http.StatusConflict, payload
	default:
		return http.StatusInternalServerError, map[string]any{
			"code": "save_failed", "message": "保存 ModsConfig.xml 失败", "detail": err.Error(),
		}
	}
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := store.ListProfiles(s.app)
		if err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "profiles_list_failed", "读取方案列表失败", err.Error()))
			return
		}
		if list == nil {
			list = []store.ProfileSummary{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"profiles": list})
	case http.MethodPost:
		var p store.Profile
		if apiErr := decodeJSON(r, &p); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		s.mu.RLock()
		firstRunDone := s.config.FirstRunDone
		s.mu.RUnlock()
		if !firstRunDone {
			writeError(w, newAPIError(http.StatusConflict, "first_run_not_confirmed", "请先在设置页确认首次启动的路径设置，再保存方案", ""))
			return
		}
		s.mu.RLock()
		if p.Version == "" {
			p.Version = s.configVersionLocked()
		}
		if p.ActiveMods == nil {
			p.ActiveMods = append([]string(nil), s.activeMods...)
		}
		if p.KnownExpansions == nil {
			p.KnownExpansions = append([]string(nil), s.knownExpansions...)
		}
		s.mu.RUnlock()
		if strings.TrimSpace(p.Name) == "" {
			writeError(w, newAPIError(http.StatusBadRequest, "invalid_profile", "方案名称不能为空", ""))
			return
		}
		// 新建方案一律生成新 ID 与时间戳，忽略请求体里可能带上的旧值。
		p.ID = ""
		p.CreatedAt = time.Time{}
		p.UpdatedAt = time.Time{}
		if err := store.SaveProfile(s.app, &p); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "profile_save_failed", "保存方案失败", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, p)
	default:
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
	}
}

type profileUpdateRequest struct {
	Name       *string   `json:"name"`
	ActiveMods *[]string `json:"activeMods"`
	Action     string    `json:"action"` // rename / duplicate / apply / update
	NewName    string    `json:"newName"`
	// 应用方案到 ModsConfig.xml 时的确认字段（与 /api/save 相同）。
	ConfirmOfficial         bool `json:"confirmOfficial"`
	ConfirmProcessUncertain bool `json:"confirmProcessUncertain"`
	ConfirmDiagnosticsError bool `json:"confirmDiagnosticsError"`
}

func (s *Server) handleProfileItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/profiles/")
	if rest == "" {
		writeError(w, newAPIError(http.StatusNotFound, "not_found", "缺少方案 ID", ""))
		return
	}
	parts := strings.Split(rest, "/")
	id := parts[0]
	if id == "compare" && r.Method == http.MethodGet && len(parts) == 1 {
		s.handleProfileCompare(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "export" && r.Method == http.MethodGet {
		p, err := store.LoadProfile(s.app, id)
		if err != nil {
			writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
			return
		}
		data, err := store.ExportProfileJSON(p)
		if err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "export_failed", "导出方案失败", err.Error()))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+id+`.json"`)
		_, _ = w.Write(data)
		return
	}
	if len(parts) != 1 {
		writeError(w, newAPIError(http.StatusNotFound, "not_found", "未知的方案操作", rest))
		return
	}
	switch r.Method {
	case http.MethodGet:
		p, err := store.LoadProfile(s.app, id)
		if err != nil {
			writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, p)
	case http.MethodPut:
		var req profileUpdateRequest
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		p, err := store.LoadProfile(s.app, id)
		if err != nil {
			writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
			return
		}
		if req.Name != nil {
			p.Name = *req.Name
		}
		if req.ActiveMods != nil {
			p.ActiveMods = *req.ActiveMods
		}
		if err := store.SaveProfile(s.app, p); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "profile_save_failed", "保存方案失败", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, p)
	case http.MethodPost:
		// 动作：duplicate / apply（仅返回该方案的启用列表，不自动写文件）
		var req profileUpdateRequest
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		switch req.Action {
		case "duplicate":
			cp, err := store.DuplicateProfile(s.app, id, req.NewName)
			if err != nil {
				writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "复制方案失败", err.Error()))
				return
			}
			writeJSON(w, http.StatusOK, cp)
		case "apply":
			p, err := store.LoadProfile(s.app, id)
			if err != nil {
				writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
				return
			}
			s.rememberProfile(id)
			writeJSON(w, http.StatusOK, map[string]any{"activeMods": p.ActiveMods, "profile": p})
		case "write":
			// 把方案直接写入 ModsConfig.xml：走与 /api/save 相同的安全写入流程，
			// 备份原因记录为 before-restore。
			p, err := store.LoadProfile(s.app, id)
			if err != nil {
				writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
				return
			}
			status, payload := s.writeProfileToGame(p, req)
			if status == http.StatusOK {
				s.rememberProfile(id)
			}
			writeJSON(w, status, payload)
		default:
			writeError(w, newAPIError(http.StatusBadRequest, "invalid_action", "未知的方案动作", req.Action))
		}
	case http.MethodDelete:
		if err := store.DeleteProfile(s.app, id); err != nil {
			if os.IsNotExist(err) {
				writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", err.Error()))
				return
			}
			writeError(w, newAPIError(http.StatusInternalServerError, "profile_delete_failed", "删除方案失败", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
	}
}

// writeProfileToGame 在持锁状态下把方案写入 ModsConfig.xml，返回 HTTP 状态码与响应体。
func (s *Server) writeProfileToGame(p *store.Profile, req profileUpdateRequest) (int, map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config.Paths.UserDataDir == "" {
		return http.StatusConflict, map[string]any{
			"code": "paths_not_configured", "message": "尚未确定用户数据目录，无法写入 ModsConfig.xml", "detail": "请先在设置页填写用户数据目录",
		}
	}
	known := p.KnownExpansions
	if len(known) == 0 {
		known = officialExpansionIDs(s.scanResultModsLocked(), s.knownExpansions)
	}
	saveReq := store.SaveRequest{
		App:                     s.app,
		ModsConfigPath:          store.ModsConfigPath(s.config.Paths.UserDataDir),
		GameVersion:             s.configVersionLocked(),
		Active:                  p.ActiveMods,
		KnownExpansions:         known,
		Mods:                    s.scanResultModsLocked(),
		Reason:                  store.ReasonBeforeRestore,
		ConfirmOfficial:         req.ConfirmOfficial,
		ConfirmProcessUncertain: req.ConfirmProcessUncertain,
		Process:                 s.Process,
		KeepBackups:             s.config.BackupsToKeep,
		ValidateActive:          s.diagnosticsValidatorLocked(p.ActiveMods, req.ConfirmDiagnosticsError),
	}
	out, err := store.SaveModsConfig(saveReq)
	if err != nil {
		return saveErrorResponse(err, out)
	}
	s.reloadModsConfigLocked()
	return http.StatusOK, map[string]any{
		"written":    true,
		"backup":     out.Backup,
		"activeMods": s.activeMods,
		"profile":    p,
	}
}

// errorDiagnosticsLocked 返回启用列表中的错误级诊断。
func (s *Server) errorDiagnosticsLocked(active []string) []rimworld.Diagnostic {
	var errors []rimworld.Diagnostic
	for _, d := range s.diagnosticsForLocked(active) {
		if d.Severity == rimworld.SeverityError {
			errors = append(errors, d)
		}
	}
	return errors
}

// rememberProfile 在未持锁时记录最近打开/写入的方案 ID。
func (s *Server) rememberProfile(id string) {
	s.mu.Lock()
	changed := s.rememberProfileLocked(id)
	cfg := s.config
	s.mu.Unlock()
	if changed {
		_ = store.SaveConfig(s.app.ConfigFile(), cfg)
	}
}

// rememberProfileLocked 更新内存里的 LastProfile，返回是否发生变化。调用方需持有写锁或独占。
func (s *Server) rememberProfileLocked(id string) bool {
	if s.config.LastProfile == id {
		return false
	}
	s.config.LastProfile = id
	return true
}

func (s *Server) handleProfileImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Filename string `json:"filename"`
		Content  string `json:"content"`
		Name     string `json:"name"`
		Format   string `json:"format"` // 可选：json / xml 文本直接传 content
		Save     bool   `json:"save"`
	}
	if apiErr := decodeJSON(r, &req); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	filename := req.Filename
	if filename == "" {
		filename = "import.json"
		if strings.HasPrefix(strings.TrimSpace(req.Content), "<") {
			filename = "import.xml"
		}
	}
	res, err := store.ImportProfileData(filename, []byte(req.Content))
	if err != nil {
		writeError(w, newAPIError(http.StatusBadRequest, "import_failed", "导入方案失败", err.Error()))
		return
	}
	var saved *store.Profile
	s.mu.RLock()
	firstRunDone := s.config.FirstRunDone
	s.mu.RUnlock()
	if (req.Save || req.Name != "") && !firstRunDone {
		writeError(w, newAPIError(http.StatusConflict, "first_run_not_confirmed", "请先在设置页确认首次启动的路径设置，再保存方案", ""))
		return
	}
	if req.Save || req.Name != "" {
		p := &store.Profile{
			Name:            req.Name,
			Version:         res.GameVersion,
			ActiveMods:      res.ActiveMods,
			KnownExpansions: res.KnownExpansions,
		}
		if p.Name == "" {
			p.Name = "导入的方案"
		}
		if err := store.SaveProfile(s.app, p); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "profile_save_failed", "保存导入方案失败", err.Error()))
			return
		}
		saved = p
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res, "profile": saved})
}

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request) {
	backups, err := store.ListBackups(s.app)
	if err != nil {
		writeError(w, newAPIError(http.StatusInternalServerError, "backups_list_failed", "读取备份列表失败", err.Error()))
		return
	}
	if backups == nil {
		backups = []store.Backup{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": backups})
}

type restoreRequest struct {
	ConfirmProcessUncertain bool `json:"confirmProcessUncertain"`
}

func (s *Server) handleBackupItem(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/backups/")
	if name == "" {
		writeError(w, newAPIError(http.StatusNotFound, "not_found", "缺少备份文件名", ""))
		return
	}
	if strings.HasSuffix(name, "/restore") {
		name = strings.TrimSuffix(name, "/restore")
		if r.Method != http.MethodPost {
			writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "恢复备份必须使用 POST", r.Method))
			return
		}
		var req restoreRequest
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		saveReq := store.SaveRequest{
			App:                     s.app,
			ModsConfigPath:          store.ModsConfigPath(s.config.Paths.UserDataDir),
			GameVersion:             s.configVersionLocked(),
			Mods:                    s.scanResultModsLocked(),
			ConfirmProcessUncertain: req.ConfirmProcessUncertain,
			KeepBackups:             s.config.BackupsToKeep,
			Process:                 s.Process,
		}
		out, err := store.RestoreBackup(saveReq, name)
		if err != nil {
			s.writeSaveError(w, err, out)
			return
		}
		s.reloadModsConfigLocked()
		writeJSON(w, http.StatusOK, map[string]any{
			"restored":   true,
			"backup":     out.Backup,
			"activeMods": s.activeMods,
		})
		return
	}
	if r.Method != http.MethodDelete {
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
		return
	}
	if err := store.DeleteBackup(s.app, name); err != nil {
		if os.IsNotExist(err) {
			writeError(w, newAPIError(http.StatusNotFound, "backup_not_found", "备份不存在", err.Error()))
			return
		}
		writeError(w, newAPIError(http.StatusBadRequest, "backup_delete_failed", "删除备份失败", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleUserRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rf, err := sort.LoadUserRulesFile(s.app.UserRulesFile())
		if err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "user_rules_read_failed", "读取用户规则失败", err.Error()))
			return
		}
		data, _ := sort.MarshalUserRules(rf)
		writeJSON(w, http.StatusOK, map[string]any{"rules": json.RawMessage(data)})
	case http.MethodPut:
		var req struct {
			// Rules 可以是按 packageId 索引的多个片段，也可以是带 rules 外层包装的完整文件。
			Rules json.RawMessage `json:"rules"`
			// 单条片段操作
			ModID      string         `json:"modId"`
			Fragment   map[string]any `json:"fragment"`
			RemoveRule *struct {
				Field  string `json:"field"`
				Target string `json:"target"`
			} `json:"removeRule"`
			ClearPosition string `json:"clearPosition"` // loadTop / loadBottom
		}
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		rf, err := sort.LoadUserRulesFile(s.app.UserRulesFile())
		if err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "user_rules_read_failed", "读取用户规则失败", err.Error()))
			return
		}
		if rf.Rules == nil {
			rf.Rules = map[string]*sort.ModRules{}
		}
		if len(req.Rules) > 0 && req.ModID == "" {
			// 完整文件或按 packageId 索引的片段集合：允许用空片段删除对应模组规则。
			parsed, err := sort.ParseUserRules(req.Rules)
			if err != nil {
				writeError(w, newAPIError(http.StatusBadRequest, "invalid_rules", "规则格式错误", err.Error()))
				return
			}
			for k, v := range parsed.Rules {
				if v == nil || v.IsEmpty() {
					delete(rf.Rules, k)
				} else {
					rf.Rules[k] = v
				}
			}
		}
		if req.ModID != "" {
			key := rimworld.NormalizeID(req.ModID)
			r := rf.Rules[key]
			if r == nil {
				r = &sort.ModRules{}
			}
			if req.RemoveRule != nil {
				sort.RemoveRuleTarget(r, req.RemoveRule.Field, req.RemoveRule.Target)
			}
			if req.ClearPosition != "" {
				switch req.ClearPosition {
				case "loadTop":
					r.LoadTop = false
					r.LoadTopComment = ""
				case "loadBottom":
					r.LoadBottom = false
					r.LoadBottomComment = ""
				}
			}
			if req.Fragment != nil {
				r = sort.MergeUserRule(r, sort.FragmentFromRaw(req.Fragment))
			}
			if r.IsEmpty() {
				delete(rf.Rules, key)
			} else {
				rf.Rules[key] = r
			}
		}
		data, err := sort.MarshalUserRules(rf)
		if err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "user_rules_save_failed", "保存用户规则失败", err.Error()))
			return
		}
		if err := os.MkdirAll(filepath.Dir(s.app.UserRulesFile()), 0o755); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "user_rules_save_failed", "创建规则目录失败", err.Error()))
			return
		}
		if err := os.WriteFile(s.app.UserRulesFile(), data, 0o644); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "user_rules_save_failed", "保存用户规则失败", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": json.RawMessage(data)})
	default:
		writeError(w, newAPIError(http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法", r.Method))
	}
}

func (s *Server) handleCommunityRules(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var req struct {
			Enabled      *bool    `json:"enabled"`
			DisabledMods []string `json:"disabledMods"`
		}
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if req.Enabled != nil {
			s.config.CommunityRulesEnabled = *req.Enabled
		}
		if req.DisabledMods != nil {
			s.config.DisabledCommunityMods = lowerList(req.DisabledMods)
		}
		if err := store.SaveConfig(s.app.ConfigFile(), s.config); err != nil {
			writeError(w, newAPIError(http.StatusInternalServerError, "config_save_failed", "保存配置失败", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":      s.config.CommunityRulesEnabled,
			"disabledMods": s.config.DisabledCommunityMods,
		})
		return
	}
	// GET: 缓存信息与规则概要
	s.mu.RLock()
	enabled := s.config.CommunityRulesEnabled
	s.mu.RUnlock()
	info, _ := os.Stat(s.app.CommunityRulesFile())
	rf, _ := sort.LoadCommunityRulesFile(s.app.CommunityRulesFile())
	resp := map[string]any{
		"enabled": enabled,
		"cached":  info != nil,
	}
	if info != nil {
		resp["downloadedAt"] = info.ModTime()
		resp["size"] = info.Size()
	}
	if rf != nil {
		resp["count"] = len(rf.Rules)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCommunityRulesUpdate(w http.ResponseWriter, r *http.Request) {
	url := r.URL.Query().Get("url")
	if url == "" {
		var req struct {
			URL string `json:"url"`
		}
		if apiErr := decodeJSON(r, &req); apiErr != nil {
			writeError(w, apiErr)
			return
		}
		url = req.URL
	}
	if url == "" {
		url = communityRulesURL
	}
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		writeError(w, newAPIError(http.StatusBadRequest, "invalid_url", "只接受 http(s) 地址", url))
		return
	}
	downloader := fetchURL
	if s.Downloader != nil {
		downloader = s.Downloader
	}
	data, err := downloader(url)
	if err != nil {
		// 下载失败保留旧缓存
		writeError(w, newAPIError(http.StatusBadGateway, "download_failed", "下载社区规则失败，已保留旧缓存", err.Error()))
		return
	}
	if _, err := sort.ParseCommunityRules(data); err != nil {
		writeError(w, newAPIError(http.StatusBadGateway, "invalid_rules_file", "下载的社区规则格式不正确，已保留旧缓存", err.Error()))
		return
	}
	if err := os.MkdirAll(s.app.CacheDir(), 0o755); err != nil {
		writeError(w, newAPIError(http.StatusInternalServerError, "cache_failed", "写入缓存失败", err.Error()))
		return
	}
	tmp := s.app.CommunityRulesFile() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		writeError(w, newAPIError(http.StatusInternalServerError, "cache_failed", "写入缓存失败", err.Error()))
		return
	}
	if err := os.Rename(tmp, s.app.CommunityRulesFile()); err != nil {
		_ = os.Remove(tmp)
		writeError(w, newAPIError(http.StatusInternalServerError, "cache_failed", "写入缓存失败", err.Error()))
		return
	}
	rf, _ := sort.ParseCommunityRules(data)
	writeJSON(w, http.StatusOK, map[string]any{"updated": true, "count": len(rf.Rules)})
}

const communityRulesURL = "https://raw.githubusercontent.com/RimSort/Community-Rules-Database/main/communityRules.json"

// fetchURL 是可替换的下载入口（测试注入）。
var fetchURL = defaultFetchURL

var fetchClient = &http.Client{Timeout: 60 * time.Second}

func defaultFetchURL(url string) ([]byte, error) {
	resp, err := fetchClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// handleProfileCompare 对比两个配置方案：新增、移除与相对顺序变化。
func (s *Server) handleProfileCompare(w http.ResponseWriter, r *http.Request) {
	aID := r.URL.Query().Get("a")
	bID := r.URL.Query().Get("b")
	if aID == "" || bID == "" {
		writeError(w, newAPIError(http.StatusBadRequest, "missing_params", "对比方案需要提供 a 和 b 两个方案 ID", ""))
		return
	}
	a, err := store.LoadProfile(s.app, aID)
	if err != nil {
		writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", aID+": "+err.Error()))
		return
	}
	b, err := store.LoadProfile(s.app, bID)
	if err != nil {
		writeError(w, newAPIError(http.StatusNotFound, "profile_not_found", "方案不存在", bID+": "+err.Error()))
		return
	}
	norm := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, id := range list {
			id = rimworld.NormalizeID(id)
			if id != "" {
				out = append(out, id)
			}
		}
		return out
	}
	aList, bList := norm(a.ActiveMods), norm(b.ActiveMods)
	aSet, bSet := map[string]bool{}, map[string]bool{}
	aPos, bPos := map[string]int{}, map[string]int{}
	for i, id := range aList {
		aSet[id] = true
		if _, ok := aPos[id]; !ok {
			aPos[id] = i
		}
	}
	for i, id := range bList {
		bSet[id] = true
		if _, ok := bPos[id]; !ok {
			bPos[id] = i
		}
	}
	type diffItem struct {
		PackageID string `json:"packageId"`
		A         int    `json:"aIndex"`
		B         int    `json:"bIndex"`
	}
	onlyA := []diffItem{}
	onlyB := []diffItem{}
	reordered := []diffItem{}
	for i, id := range aList {
		if !bSet[id] {
			onlyA = append(onlyA, diffItem{PackageID: id, A: i, B: -1})
		}
	}
	for i, id := range bList {
		if !aSet[id] {
			onlyB = append(onlyB, diffItem{PackageID: id, A: -1, B: i})
		} else if aPos[id] != i {
			reordered = append(reordered, diffItem{PackageID: id, A: aPos[id], B: i})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"a":         map[string]any{"id": a.ID, "name": a.Name, "count": len(aList)},
		"b":         map[string]any{"id": b.ID, "name": b.Name, "count": len(bList)},
		"onlyInA":   onlyA,
		"onlyInB":   onlyB,
		"reordered": reordered,
		"identical": len(onlyA) == 0 && len(onlyB) == 0 && len(reordered) == 0,
	})
}

// allRuleKeys 返回 map 的所有键。
func allRuleKeys(m map[string]*sort.ResolvedRules) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (s *Server) probeNotesLocked() []string {
	if s.probe == nil {
		return nil
	}
	return s.probe.Notes
}

// probeCandidatesLocked 返回探测命中的全部候选路径与依据，供设置页展示候选列表。
func (s *Server) probeCandidatesLocked() map[string]any {
	if s.probe == nil {
		return nil
	}
	convert := func(list []scan.Source) []map[string]string {
		out := make([]map[string]string, 0, len(list))
		for _, src := range list {
			out = append(out, map[string]string{"path": src.Path, "detail": src.Detail})
		}
		return out
	}
	return map[string]any{
		"steamRoots":   convert(s.probe.SteamRoots),
		"steamLibs":    convert(s.probe.SteamLibs),
		"gameDirs":     convert(s.probe.GameDirs),
		"localModDirs": convert(s.probe.LocalModDirs),
		"workshopDirs": convert(s.probe.WorkshopDirs),
		"userDataDirs": convert(s.probe.UserDataDirs),
		"chosen":       s.probeDetected,
		"notes":        s.probe.Notes,
	}
}
