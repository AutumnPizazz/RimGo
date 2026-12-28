package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ProcessDetector 把进程列表来源做成可替换的，便于在测试里注入假进程名。
type ProcessDetector struct {
	// ListProcesses 返回当前运行的进程信息（comm/cmdline/name 等）。
	// 为空时使用当前平台的默认实现。
	ListProcesses func() ([]ProcessInfo, error)
	// Platform 可注入平台名（默认 runtime.GOOS）。
	Platform string
}

// ProcessInfo 是一个运行中进程的可识别信息。
type ProcessInfo struct {
	Name    string // 可执行文件名或 comm
	Cmdline string // 完整命令行（如果有）
}

// ProcessCheckResult 是游戏运行检测结果。
type ProcessCheckResult struct {
	Running bool
	// Uncertain 表示检测失败（命令不可用、权限不足），写入前必须提示用户确认。
	Uncertain bool
	Detail    string
	Matches   []ProcessInfo
}

// gameProcessNames 覆盖三平台的所有 RimWorld 进程名（含 1.7 的 RimWorld）。
var gameProcessNames = []string{
	"RimWorld.exe", "RimWorldWin64.exe", "RimWorldWin.exe",
	"RimWorld.dll", "RimWorld",
	"RimWorldLinux", "RimWorldLinux.x86_64",
	"RimWorldMac",
}

// matchGameProcess 判断单个进程是否 RimWorld。
func matchGameProcess(p ProcessInfo) bool {
	name := strings.TrimSpace(p.Name)
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	for _, want := range gameProcessNames {
		if strings.EqualFold(base, want) || strings.EqualFold(name, want) {
			return true
		}
	}
	cmd := strings.ToLower(p.Cmdline)
	if cmd != "" && strings.Contains(cmd, "rimworld.dll") {
		return true
	}
	// cmdline 首项也可能是可执行文件名
	if cmd != "" {
		fields := strings.Fields(cmd)
		if len(fields) > 0 {
			first := filepath.Base(strings.ReplaceAll(strings.Trim(fields[0], `"`), "\\", "/"))
			for _, want := range gameProcessNames {
				if strings.EqualFold(first, want) {
					return true
				}
			}
		}
	}
	return false
}

// MatchGameProcess 判断单个进程是否算作 RimWorld 正在运行（导出供测试使用）。
func MatchGameProcess(p ProcessInfo) bool { return matchGameProcess(p) }

// CheckGameProcess 检测游戏是否在运行。
func CheckGameProcess(det *ProcessDetector) ProcessCheckResult {
	if det == nil {
		det = &ProcessDetector{}
	}
	lister := det.ListProcesses
	if lister == nil {
		lister = defaultListProcesses(det.Platform)
	}
	procs, err := lister()
	if err != nil {
		return ProcessCheckResult{Uncertain: true, Detail: "无法确认游戏是否在运行：" + err.Error()}
	}
	var matches []ProcessInfo
	for _, p := range procs {
		if matchGameProcess(p) {
			matches = append(matches, p)
		}
	}
	if len(matches) > 0 {
		return ProcessCheckResult{Running: true, Matches: matches}
	}
	return ProcessCheckResult{}
}

func defaultListProcesses(platform string) func() ([]ProcessInfo, error) {
	if platform == "" {
		platform = runtime.GOOS
	}
	switch platform {
	case "linux":
		return listLinuxProcesses
	case "windows":
		return listWindowsProcesses
	default:
		return listDarwinProcesses
	}
}

func listLinuxProcesses() ([]ProcessInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []ProcessInfo
	for _, e := range entries {
		if !e.IsDir() || !isAllDigits(e.Name()) {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		info := ProcessInfo{}
		if data, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
			info.Name = strings.TrimSpace(string(data))
		}
		if data, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
			info.Cmdline = strings.TrimSpace(strings.ReplaceAll(string(data), "\x00", " "))
		}
		if info.Name == "" && info.Cmdline == "" {
			continue
		}
		out = append(out, info)
	}
	return out, nil
}

// ListProcessNames 允许测试注入假进程列表。
func ListProcessNames(names ...string) func() ([]ProcessInfo, error) {
	return func() ([]ProcessInfo, error) {
		out := make([]ProcessInfo, 0, len(names))
		for _, n := range names {
			out = append(out, ProcessInfo{Name: n})
		}
		return out, nil
	}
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
