//go:build darwin

package store

import (
	"os/exec"
	"strings"
)

// listDarwinProcesses 按文档用 exec 调 pgrep 枚举 RimWorld 进程名。
// 逐个进程名执行 pgrep -x，避免把无关进程带进来；任何一次执行失败都视为检测失败，
// 由上层按“不确定”处理。
func listDarwinProcesses() ([]ProcessInfo, error) {
	names := []string{"RimWorldMac", "RimWorld", "RimWorldLinux", "RimWorld.dll"}
	var procs []ProcessInfo
	seen := map[string]bool{}
	for _, name := range names {
		out, err := exec.Command("pgrep", "-x", name).Output()
		if err != nil {
			// pgrep 未命中时返回退出码 1，不是错误。
			if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
				continue
			}
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			pid := strings.TrimSpace(line)
			if pid == "" || seen[pid] {
				continue
			}
			seen[pid] = true
			procs = append(procs, ProcessInfo{Name: name})
		}
	}
	return procs, nil
}
