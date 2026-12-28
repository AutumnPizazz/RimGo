// Package scan 负责三平台路径探测与本地/工坊模组发现。
package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Platform 表示注入的平台名，用于在 Linux 上测试 Windows/macOS 分支。
type Platform string

const (
	PlatformLinux   Platform = "linux"
	PlatformWindows Platform = "windows"
	PlatformDarwin  Platform = "darwin"
)

// Env 是探测所需的环境依赖，便于测试注入。
type Env struct {
	Platform Platform
	Home     string
	// Getenv 读取环境变量；为空时使用 os.Getenv。
	Getenv func(string) string
	// ReadRegistry 读取 Windows 注册表值；nil 表示不支持/读取失败。
	// 参数依次为 hive、key、value。
	ReadRegistry func(hive, key, value string) (string, bool)
	// ReadRegistrySubtree 读取某个注册表键下所有子键的同名值
	// （例如 HKLM\SOFTWARE\WOW6432Node\GOG.com\Games\*\path）。
	ReadRegistrySubtree func(hive, key, value string) []string
}

func (e *Env) getenv(key string) string {
	if e.Getenv != nil {
		return e.Getenv(key)
	}
	return os.Getenv(key)
}

// Source 描述一个探测命中路径及其来源依据。
type Source struct {
	Path   string `json:"path"`
	Detail string `json:"detail"`
}

// ProbeResult 是整套路径探测的结果。
type ProbeResult struct {
	SteamRoots   []Source    `json:"steamRoots"`
	SteamLibs    []Source    `json:"steamLibs"`
	GameDirs     []Source    `json:"gameDirs"`
	LocalModDirs []Source    `json:"localModDirs"`
	WorkshopDirs []Source    `json:"workshopDirs"`
	UserDataDirs []Source    `json:"userDataDirs"`
	Chosen       ChosenPaths `json:"chosen"`
	Notes        []string    `json:"notes"`
}

// ChosenPaths 是默认采用的路径集合。
type ChosenPaths struct {
	GameDir      string   `json:"gameDir"`
	LocalModsDir string   `json:"localModsDir"`
	WorkshopDirs []string `json:"workshopDirs"`
	UserDataDir  string   `json:"userDataDir"`
	GameVersion  string   `json:"gameVersion"`
}

// DefaultEnv 返回按当前运行环境构造的 Env。
func DefaultEnv() *Env {
	env := &Env{Platform: platformName(), Home: homeDir()}
	if env.Platform == PlatformWindows {
		env.ReadRegistry = defaultReadRegistry
		env.ReadRegistrySubtree = defaultReadRegistrySubtree
	}
	return env
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return ""
}

var (
	pathKeyRe = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	oldLibRe  = regexp.MustCompile(`^\s*"\d+"\s+"([^"]+)"\s*$`)
)

// parseLibraryFolders 解析 libraryfolders.vdf，返回库路径列表。
// 同时兼容新版 "path" 键与旧版数字键直接指向路径的结构。
func parseLibraryFolders(data []byte) []string {
	var paths []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(strings.TrimSpace(p))
		if p == "" || p == "." || seen[p] {
			return
		}
		seen[p] = true
		paths = append(paths, p)
	}
	hasPathKeys := false
	for _, line := range strings.Split(string(data), "\n") {
		if m := pathKeyRe.FindStringSubmatch(line); m != nil {
			hasPathKeys = true
			add(m[1])
		}
	}
	if hasPathKeys {
		return paths
	}
	// 旧版结构没有 "path" 键，只有 "1" "/path" 这样的键值对；排除 apps 中纯数字的值。
	for _, line := range strings.Split(string(data), "\n") {
		if m := oldLibRe.FindStringSubmatch(line); m != nil && !isAllDigits(m[1]) {
			add(m[1])
		}
	}
	return paths
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func addSource(list []Source, path, detail string, seen map[string]bool) []Source {
	path = filepath.Clean(path)
	if path == "" || path == "." || seen[path] {
		return list
	}
	seen[path] = true
	return append(list, Source{Path: path, Detail: detail})
}

// steamRootCandidates 返回当前平台可能的 Steam 根目录及来源说明。
func steamRootCandidates(env *Env) []Source {
	var out []Source
	seen := map[string]bool{}
	add := func(p, detail string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if !isDir(p) {
			return
		}
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, Source{Path: p, Detail: detail})
	}
	home := env.Home
	switch env.Platform {
	case PlatformWindows:
		if env.ReadRegistry != nil {
			for _, key := range []string{`SOFTWARE\Valve\Steam`, `SOFTWARE\WOW6432Node\Valve\Steam`} {
				for _, hive := range []string{"HKLM", "HKCU"} {
					if p, ok := env.ReadRegistry(hive, key, "InstallPath"); ok && p != "" {
						add(p, "注册表 "+hive+"\\"+key+"\\InstallPath")
					}
				}
			}
			if p, ok := env.ReadRegistry("HKCU", `Software\Valve\Steam`, "SteamPath"); ok && p != "" {
				add(p, `注册表 HKCU\Software\Valve\Steam\SteamPath`)
			}
		}
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if base := env.getenv(key); base != "" {
				add(filepath.Join(base, "Steam"), "环境变量 "+key)
			}
		}
		if home != "" {
			add(filepath.Join(home, "AppData", "Local", "Steam"), "Windows 用户目录 Steam")
		}
	case PlatformDarwin:
		if home != "" {
			add(filepath.Join(home, "Library", "Application Support", "Steam"), "macOS 默认 Steam 目录")
		}
	default:
		if root := env.getenv("STEAM_ROOT"); root != "" {
			add(root, "环境变量 STEAM_ROOT")
		}
		if xdg := env.getenv("XDG_DATA_HOME"); xdg != "" {
			add(filepath.Join(xdg, "Steam"), "环境变量 XDG_DATA_HOME")
		}
		if home != "" {
			add(filepath.Join(home, ".local", "share", "Steam"), "Linux 默认 Steam 目录")
			add(filepath.Join(home, ".steam", "steam"), "Linux ~/.steam/steam")
			add(filepath.Join(home, ".steam", "root"), "Linux ~/.steam/root")
			add(filepath.Join(home, ".steam", "debian-installation"), "Linux ~/.steam/debian-installation")
			add(filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"), "Snap Steam 目录")
			add(filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"), "Flatpak Steam 目录")
		}
	}
	return out
}

// steamUserDataLinuxCandidates 返回 Linux 用户数据目录候选（不含 Proton，Proton 依赖库列表）。
func userDataCandidates(env *Env, steamLibs []string) []Source {
	var out []Source
	home := env.Home
	appLocalLow := filepath.Join("AppData", "LocalLow", "Ludeon Studios")
	switch env.Platform {
	case PlatformWindows:
		if home != "" {
			out = append(out,
				Source{Path: filepath.Join(home, appLocalLow, "RimWorld by Ludeon Studios"), Detail: "AppData/LocalLow（1.7）"},
				Source{Path: filepath.Join(home, appLocalLow, "RimWorld"), Detail: "AppData/LocalLow（旧版）"},
			)
		}
	case PlatformDarwin:
		if home != "" {
			out = append(out,
				Source{Path: filepath.Join(home, "Library", "Application Support", "Ludeon Studios", "RimWorld"), Detail: "macOS 1.7 路径"},
				Source{Path: filepath.Join(home, "Library", "Application Support", "RimWorld"), Detail: "macOS 旧版路径"},
			)
		}
	default:
		if home != "" {
			out = append(out,
				Source{Path: filepath.Join(home, ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios"), Detail: "Linux 默认 unity3d 配置目录"},
				Source{Path: filepath.Join(home, ".config", "unity3d", "Ludeon Studios", "RimWorld"), Detail: "Linux 旧版 unity3d 配置目录"},
				Source{Path: filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", "config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios"), Detail: "Flatpak Steam unity3d 配置目录"},
			)
		}
		for _, lib := range steamLibs {
			p := filepath.Join(lib, "steamapps", "compatdata", "294100", "pfx", "drive_c", "users", "steamuser", appLocalLow, "RimWorld by Ludeon Studios")
			out = append(out, Source{Path: p, Detail: "Proton 前缀（来自 " + lib + "）"})
		}
	}
	return out
}

func validateGameDir(dir string, platform Platform) (string, bool) {
	if !isDir(filepath.Join(dir, "Data")) {
		return "", false
	}
	if platform == PlatformDarwin && strings.HasSuffix(dir, ".app") {
		if !isDir(filepath.Join(dir, "Contents")) {
			return "", false
		}
	}
	version := ""
	if v, ok := readVersionTxt(dir); ok {
		version = v
	} else if !hasGameExecutable(dir, platform) {
		return "", false
	}
	return version, true
}

func readVersionTxt(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "Version.txt"))
	if err != nil {
		return "", false
	}
	v := strings.TrimSpace(strings.TrimPrefix(string(data), "\xEF\xBB\xBF"))
	if v == "" {
		return "", false
	}
	return v, true
}

var gameExecutableNames = []string{
	"RimWorld", "RimWorldLinux", "RimWorldLinux.x86_64",
	"RimWorldMac", "RimWorld.app",
	"RimWorld.exe", "RimWorldWin64.exe", "RimWorldWin.exe",
}

func hasGameExecutable(dir string, platform Platform) bool {
	for _, name := range gameExecutableNames {
		p := filepath.Join(dir, name)
		if isFile(p) {
			return true
		}
	}
	if platform == PlatformDarwin {
		// macOS 的 .app 包
		if matches, _ := filepath.Glob(filepath.Join(dir, "RimWorld*.app")); len(matches) > 0 {
			for _, m := range matches {
				if isDir(filepath.Join(m, "Contents")) {
					return true
				}
			}
		}
	}
	return false
}

// Probe 执行整套路径探测，不搜索整个磁盘。
func Probe(env *Env) *ProbeResult {
	if env == nil {
		env = DefaultEnv()
	}
	res := &ProbeResult{}
	rootSeen := map[string]bool{}

	// 1. Steam 根目录
	steamRoots := steamRootCandidates(env)
	for _, s := range steamRoots {
		res.SteamRoots = addSource(res.SteamRoots, s.Path, s.Detail, rootSeen)
	}

	// 2. Steam 库
	libSeen := map[string]bool{}
	addLib := func(p, detail string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || libSeen[p] {
			return
		}
		if !isDir(p) {
			res.Notes = append(res.Notes, "Steam 库路径不存在或不可读，已跳过: "+p+"（"+detail+"）")
			return
		}
		libSeen[p] = true
		res.SteamLibs = append(res.SteamLibs, Source{Path: p, Detail: detail})
	}
	for _, root := range res.SteamRoots {
		vdf := filepath.Join(root.Path, "steamapps", "libraryfolders.vdf")
		data, err := os.ReadFile(vdf)
		if err != nil {
			// 即使没有 libraryfolders.vdf，也把 Steam 根自身算作一个库
			addLib(root.Path, "Steam 根目录（未找到 libraryfolders.vdf）")
			res.Notes = append(res.Notes, "未找到 "+vdf+"，使用 Steam 根目录作为库")
			continue
		}
		libs := parseLibraryFolders(data)
		if len(libs) == 0 {
			addLib(root.Path, "Steam 根目录（libraryfolders.vdf 无条目）")
			continue
		}
		for _, lib := range libs {
			addLib(lib, "libraryfolders.vdf "+vdf)
		}
	}

	// 3. 游戏目录（Steam）
	gameSeen := map[string]bool{}
	type gameCandidate struct {
		source Source
		ver    string
	}
	var games []gameCandidate
	addGame := func(path, detail, version string) {
		path = filepath.Clean(path)
		if path == "" || path == "." || gameSeen[path] {
			return
		}
		gameSeen[path] = true
		games = append(games, gameCandidate{Source{Path: path, Detail: detail}, version})
		res.GameDirs = append(res.GameDirs, Source{Path: path, Detail: detail})
	}
	for _, lib := range res.SteamLibs {
		dir := filepath.Join(lib.Path, "steamapps", "common", "RimWorld")
		if !isDir(dir) {
			continue
		}
		ver, ok := validateGameDir(dir, env.Platform)
		if !ok {
			res.Notes = append(res.Notes, "候选游戏目录校验失败（缺少 Data/ 或版本信息）: "+dir)
			continue
		}
		addGame(dir, "Steam 库 "+lib.Path, ver)
	}

	// 4. 非 Steam 安装
	for _, c := range standaloneCandidates(env) {
		ver, ok := validateGameDir(c.Path, env.Platform)
		if !ok {
			res.Notes = append(res.Notes, "候选游戏目录校验失败: "+c.Path+"（"+c.Detail+"）")
			continue
		}
		addGame(c.Path, c.Detail, ver)
	}

	// 选择默认游戏目录：优先 Steam 库顺序，其次非 Steam（保持发现顺序）
	if len(games) > 0 {
		res.Chosen.GameDir = games[0].source.Path
		res.Chosen.GameVersion = games[0].ver
		// 本地 Mods：每个检测到的游戏目录一个
		modSeen := map[string]bool{}
		for _, g := range games {
			mods := filepath.Join(g.source.Path, "Mods")
			res.LocalModDirs = addSource(res.LocalModDirs, mods, "游戏目录 "+g.source.Path, modSeen)
		}
		res.Chosen.LocalModsDir = filepath.Join(res.Chosen.GameDir, "Mods")
	}

	// 5. 工坊目录
	wsSeen := map[string]bool{}
	for _, lib := range res.SteamLibs {
		ws := filepath.Join(lib.Path, "steamapps", "workshop", "content", "294100")
		if !isDir(ws) {
			continue
		}
		res.WorkshopDirs = addSource(res.WorkshopDirs, ws, "Steam 库 "+lib.Path, wsSeen)
	}
	for _, ws := range res.WorkshopDirs {
		res.Chosen.WorkshopDirs = append(res.Chosen.WorkshopDirs, ws.Path)
	}

	// 6. 用户数据目录
	libPaths := make([]string, 0, len(res.SteamLibs))
	for _, lib := range res.SteamLibs {
		libPaths = append(libPaths, lib.Path)
	}
	candidates := userDataCandidates(env, libPaths)
	firstExisting := ""
	for _, c := range candidates {
		if !isDir(c.Path) {
			continue
		}
		if firstExisting == "" {
			firstExisting = c.Path
		}
		if isFile(filepath.Join(c.Path, "Config", "ModsConfig.xml")) {
			res.Chosen.UserDataDir = c.Path
			break
		}
	}
	existingSeen := map[string]bool{}
	for _, c := range candidates {
		if isDir(c.Path) {
			res.UserDataDirs = addSource(res.UserDataDirs, c.Path, c.Detail, existingSeen)
		}
	}
	if res.Chosen.UserDataDir == "" {
		if firstExisting != "" {
			res.Chosen.UserDataDir = firstExisting
		}
		res.Notes = append(res.Notes, "用户数据目录中未找到 Config/ModsConfig.xml")
	}
	return res
}

// standaloneCandidates 返回非 Steam 安装的候选路径（不保证存在）。
func standaloneCandidates(env *Env) []Source {
	var out []Source
	seen := map[string]bool{}
	add := func(p, detail string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, Source{Path: p, Detail: detail})
	}
	addAll := func(items []Source) {
		for _, it := range items {
			add(it.Path, it.Detail)
		}
	}
	home := env.Home
	switch env.Platform {
	case PlatformWindows:
		if home != "" {
			installed := filepath.Join(home, "AppData", "Roaming", "heroic", "gog_store", "installed.json")
			for _, p := range heroicInstallPaths(installed) {
				add(p, "Heroic installed.json ("+installed+")")
			}
		}
		if env.ReadRegistrySubtree != nil {
			for _, v := range env.ReadRegistrySubtree("HKLM", `SOFTWARE\WOW6432Node\GOG.com\Games`, "path") {
				add(v, "GOG Galaxy 注册表 HKLM\\SOFTWARE\\WOW6432Node\\GOG.com\\Games\\*\\path")
			}
		} else if env.ReadRegistry != nil {
			if v, ok := env.ReadRegistry("HKLM", `SOFTWARE\WOW6432Node\GOG.com\Games`, "path"); ok && v != "" {
				add(v, "GOG Galaxy 注册表 HKLM\\SOFTWARE\\WOW6432Node\\GOG.com\\Games")
			}
		}
		var bases []string
		if home != "" {
			bases = append(bases, filepath.Join(home, "GOG Games"), filepath.Join(home, "Games"))
		}
		bases = append(bases, `C:\GOG Games`)
		addAll(searchStandaloneBases(bases, "Windows 标准目录", env.Platform))
		add(`C:\Program Files (x86)\RimWorld`, "Windows 默认安装路径")
	case PlatformDarwin:
		if home != "" {
			addAll(searchStandaloneBases([]string{"/Applications", filepath.Join(home, "Applications")}, "macOS Applications 目录", env.Platform))
		}
	default:
		if home != "" {
			installed := filepath.Join(home, ".config", "heroic", "gog_store", "installed.json")
			for _, p := range heroicInstallPaths(installed) {
				add(p, "Heroic installed.json ("+installed+")")
			}
			addAll(searchStandaloneBases([]string{filepath.Join(home, "GOG Games"), filepath.Join(home, "Games")}, "Linux 标准目录", env.Platform))
		}
	}
	return out
}

func searchStandaloneBases(bases []string, detail string, platform Platform) []Source {
	var out []Source
	for _, base := range bases {
		out = append(out, shallowSearch(base, detail, platform)...)
	}
	return out
}

// shallowSearch 有界浅层探测：最多 2 层目录、每目录最多 500 项，跳过符号链接和隐藏目录。
func shallowSearch(base, detail string, platform Platform) []Source {
	const maxEntries = 500
	var out []Source
	seen := map[string]bool{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		if len(entries) > maxEntries {
			entries = entries[:maxEntries]
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			info, err := os.Lstat(full)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if !info.IsDir() {
				continue
			}
			if isLikelyGameDir(full, platform, name) {
				key := filepath.Clean(full)
				if !seen[key] {
					seen[key] = true
					out = append(out, Source{Path: key, Detail: detail})
				}
				continue
			}
			if depth < 2 {
				walk(full, depth+1)
			}
		}
	}
	if isDir(base) {
		walk(base, 1)
	}
	return out
}

func isLikelyGameDir(dir string, platform Platform, name string) bool {
	if !isDir(filepath.Join(dir, "Data")) {
		return false
	}
	if platform == PlatformDarwin {
		if strings.HasSuffix(name, ".app") {
			return isDir(filepath.Join(dir, "Contents"))
		}
		return false
	}
	if _, ok := readVersionTxt(dir); ok {
		return true
	}
	return hasGameExecutable(dir, platform)
}

func heroicInstallPaths(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var paths []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if p, ok := t["install_path"].(string); ok && p != "" && !contains(paths, p) {
				paths = append(paths, p)
			}
			for _, val := range t {
				walk(val)
			}
		case []any:
			for _, item := range t {
				walk(item)
			}
		}
	}
	walk(doc)
	return paths
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// SortedUnique 返回排序去重后的字符串列表，供稳定输出使用。
func SortedUnique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
