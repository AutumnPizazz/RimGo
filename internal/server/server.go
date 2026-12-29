package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"rimgo/internal/rimworld"
	"rimgo/internal/scan"
	"rimgo/internal/sort"
	"rimgo/internal/store"
)

// Server 持有应用状态并提供本地 HTTP API。
type Server struct {
	mu       sync.RWMutex
	app      store.AppPaths
	env      *scan.Env
	config   *store.Config
	cfgFound bool
	probe    *scan.ProbeResult
	// probeDetected 保存当前探测的原始默认路径，不受手动覆盖影响，用于回退自动探测。
	probeDetected scan.ChosenPaths
	scanRes       *scan.ScanResult
	// activeMods 是最近一次从 ModsConfig.xml 读取到的启用列表。
	activeMods []string
	// modsConfigErr 记录读取 ModsConfig.xml 的错误（缺失时为 nil 且 configMissing=true）。
	configMissing   bool
	modsConfigErr   string
	modsConfigVer   string
	knownExpansions []string
	port            int
	token           string
	// quit 关闭服务。
	quitCh chan struct{}
	// Test hooks
	quit func()
	// Process 是可注入的进程检测器。
	Process *store.ProcessDetector
	// Downloader 可替换社区规则下载实现（测试注入）。
	Downloader func(url string) ([]byte, error)
}

// Options 是创建 Server 的选项。
type Options struct {
	DataDir string
	Env     *scan.Env
	Port    int
	// NoScan 跳过启动时扫描（测试用）。
	NoScan bool
	// Process 是可注入的进程检测器（测试用）。
	Process *store.ProcessDetector
}

// SetQuitFunc 设置退出回调（关闭监听器等）。
func (s *Server) SetQuitFunc(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn != nil {
		s.quit = fn
	}
}

// New 创建服务器并加载配置、探测路径、扫描模组。
func New(opts Options) (*Server, error) {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = store.DefaultDataDir()
	}
	env := opts.Env
	if env == nil {
		env = scan.DefaultEnv()
	}
	s := &Server{
		app:     store.AppPaths{DataDir: dataDir},
		env:     env,
		port:    opts.Port,
		token:   randomToken(),
		quitCh:  make(chan struct{}),
		quit:    func() {},
		Process: opts.Process,
	}
	cfg, found, err := store.LoadConfig(s.app.ConfigFile())
	if err != nil {
		return nil, fmt.Errorf("读取应用配置失败: %w", err)
	}
	s.config = cfg
	s.cfgFound = found
	if !opts.NoScan {
		s.refreshLocked()
	}
	return s, nil
}

// refreshLocked 重新探测路径并扫描模组、读取 ModsConfig.xml。调用方需持有写锁或独占。
func (s *Server) refreshLocked() {
	s.runProbeLocked()
	s.mergeProbeResultsLocked()
	s.applyPathsToChosen()
	s.scanAndLoad()
}

// runProbeLocked 执行探测并保存原始默认路径，随后再由 applyPathsToChosen 叠加手动覆盖。
func (s *Server) runProbeLocked() {
	s.probe = scan.Probe(s.env)
	s.probeDetected = s.probe.Chosen
	s.probeDetected.WorkshopDirs = append([]string(nil), s.probe.Chosen.WorkshopDirs...)
}

func (s *Server) applyPathsToChosen() {
	cfg := s.config
	if s.probe == nil {
		return
	}
	effective := s.probeDetected
	effective.WorkshopDirs = append([]string(nil), s.probeDetected.WorkshopDirs...)
	// 手动修改过的路径优先于原始探测结果。
	if cfg.ManualPaths["gameDir"] && cfg.Paths.GameDir != "" {
		effective.GameDir = cfg.Paths.GameDir
		if v, ok := readVersionFile(cfg.Paths.GameDir); ok {
			effective.GameVersion = v
		}
	} else if s.probeDetected.GameDir != "" && !cfg.ManualPaths["gameDir"] {
		cfg.Paths.GameDir = s.probeDetected.GameDir
	}
	if cfg.ManualPaths["localModsDir"] && cfg.Paths.LocalModsDir != "" {
		effective.LocalModsDir = cfg.Paths.LocalModsDir
	} else if s.probeDetected.LocalModsDir != "" && !cfg.ManualPaths["localModsDir"] {
		cfg.Paths.LocalModsDir = s.probeDetected.LocalModsDir
	}
	if cfg.ManualPaths["userDataDir"] && cfg.Paths.UserDataDir != "" {
		effective.UserDataDir = cfg.Paths.UserDataDir
	} else if s.probeDetected.UserDataDir != "" && !cfg.ManualPaths["userDataDir"] {
		cfg.Paths.UserDataDir = s.probeDetected.UserDataDir
	}
	if cfg.ManualPaths["workshopDirs"] {
		effective.WorkshopDirs = append([]string(nil), cfg.WorkshopDirs...)
	} else {
		cfg.WorkshopDirs = append([]string(nil), s.probeDetected.WorkshopDirs...)
		effective.WorkshopDirs = append([]string(nil), s.probeDetected.WorkshopDirs...)
	}
	s.probe.Chosen = effective
}

func readVersionFile(gameDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(gameDir, "Version.txt"))
	if err != nil {
		return "", false
	}
	v := strings.TrimSpace(strings.TrimPrefix(string(data), "\xEF\xBB\xBF"))
	return v, v != ""
}

func (s *Server) scanAndLoad() {
	input := scan.ScanInput{}
	if s.probe != nil {
		if s.probe.Chosen.GameDir != "" {
			input.GameDirs = []string{s.probe.Chosen.GameDir}
		}
		if s.probe.Chosen.LocalModsDir != "" {
			// 避免和游戏目录相同的 Mods 目录重复；扫描器按路径去重。
			input.LocalModDirs = []string{s.probe.Chosen.LocalModsDir}
		}
		input.WorkshopDirs = append([]string(nil), s.probe.Chosen.WorkshopDirs...)
	}
	cacheHit := false
	if s.app.DataDir != "" {
		s.scanRes, cacheHit = scan.ScanCached(input, s.app.ModsCacheFile())
	} else {
		s.scanRes = scan.Scan(input)
	}
	_ = cacheHit
	s.reloadModsConfigLocked()
}

func (s *Server) reloadModsConfigLocked() {
	s.activeMods = nil
	s.configMissing = false
	s.modsConfigErr = ""
	s.modsConfigVer = ""
	s.knownExpansions = nil
	userData := ""
	if s.probe != nil {
		userData = s.probe.Chosen.UserDataDir
	}
	if userData == "" {
		s.configMissing = true
		return
	}
	path := store.ModsConfigPath(userData)
	mc, err := rimworld.ReadModsConfig(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.configMissing = true
			return
		}
		s.modsConfigErr = err.Error()
		return
	}
	s.activeMods = append([]string(nil), mc.ActiveMods...)
	s.modsConfigVer = mc.Version
	s.knownExpansions = append([]string(nil), mc.KnownExpansions...)
}

// Token 返回当前会话令牌，页面会把它写进 JS。
func (s *Server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

// SetPort 在监听成功后记录实际端口。
func (s *Server) SetPort(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.port = port
}

// Handler 返回带安全防护的 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/static/", s.guard(s.handleStatic, false))
	mux.HandleFunc("/", s.guard(s.handleIndex, false))
	mux.HandleFunc("/api/state", s.guard(s.handleState, false))
	mux.HandleFunc("/api/probe", s.guard(s.handleProbe, true))
	mux.HandleFunc("/api/config", s.guard(s.handleConfig, false))
	mux.HandleFunc("/api/config/update", s.guard(s.handleConfigUpdate, true))
	mux.HandleFunc("/api/probe/refresh", s.guard(s.handleProbe, true))
	mux.HandleFunc("/api/mods", s.guard(s.handleMods, false))
	mux.HandleFunc("/api/mods/physical", s.guard(s.handleModsPhysical, true))
	mux.HandleFunc("/api/preview", s.guard(s.handlePreview, false))
	mux.HandleFunc("/api/scan", s.guard(s.handleScan, true))
	mux.HandleFunc("/api/active", s.guard(s.handleActive, false))
	mux.HandleFunc("/api/diagnostics", s.guard(s.handleDiagnostics, true))
	mux.HandleFunc("/api/sort", s.guard(s.handleSort, true))
	mux.HandleFunc("/api/save", s.guard(s.handleSave, true))
	mux.HandleFunc("/api/profiles", s.guard(s.handleProfiles, true))
	mux.HandleFunc("/api/profiles/", s.guard(s.handleProfileItem, true))
	mux.HandleFunc("/api/profiles/import", s.guard(s.handleProfileImport, true))
	mux.HandleFunc("/api/backups", s.guard(s.handleBackups, false))
	mux.HandleFunc("/api/backups/", s.guard(s.handleBackupItem, true))
	mux.HandleFunc("/api/rules/user", s.guard(s.handleUserRules, true))
	mux.HandleFunc("/api/community-rules", s.guard(s.handleCommunityRules, true))
	mux.HandleFunc("/api/community-rules/update", s.guard(s.handleCommunityRulesUpdate, true))
	mux.HandleFunc("/api/quit", s.guard(s.handleQuit, true))
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "embedded page missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page := strings.Replace(string(data), "{{TOKEN}}", s.Token(), 1)
	_, _ = io.WriteString(w, page)
}

// handleStatic 提供 /static/ 下的内嵌静态资源。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/static/")
	if name == "" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := webFS.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	_, _ = w.Write(data)
}

// handleQuit 关闭程序。
func (s *Server) handleQuit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	s.mu.Lock()
	quit := s.quit
	s.mu.Unlock()
	go func() { quit() }()
}

// decodeJSON 读取 JSON 请求体。
func decodeJSON(r *http.Request, dst any) *APIError {
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return newAPIError(http.StatusBadRequest, "bad_request", "读取请求体失败", err.Error())
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return newAPIError(http.StatusBadRequest, "invalid_json", "请求体不是合法 JSON", err.Error())
	}
	return nil
}

// rulesForMods 读取用户与社区规则（只读缓存），供诊断和排序使用。
func (s *Server) rulesLocked() (*sort.RulesFile, *sort.RulesFile, sort.RuleSettings) {
	userRules, _ := sort.LoadUserRulesFile(s.app.UserRulesFile())
	if userRules == nil {
		userRules = &sort.RulesFile{Rules: map[string]*sort.ModRules{}}
	}
	community, _ := sort.LoadCommunityRulesFile(s.app.CommunityRulesFile())
	settings := sort.DefaultRuleSettings()
	settings.CommunityEnabled = s.config.CommunityRulesEnabled
	disabled := map[string]bool{}
	for _, id := range s.config.DisabledCommunityMods {
		disabled[strings.ToLower(id)] = true
	}
	settings.DisabledCommunity = disabled
	if len(s.config.RuleSourcePriority) > 0 {
		var prio []sort.SourceKind
		for _, p := range s.config.RuleSourcePriority {
			switch p {
			case "user":
				prio = append(prio, sort.SourceUser)
			case "native":
				prio = append(prio, sort.SourceNative)
			case "community":
				prio = append(prio, sort.SourceCommunity)
			}
		}
		if len(prio) > 0 {
			settings.Priority = prio
		}
	}
	return userRules, community, settings
}
