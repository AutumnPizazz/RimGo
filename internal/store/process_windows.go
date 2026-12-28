//go:build windows

package store

import (
	"os/exec"
	"strings"
)

func listWindowsProcesses() ([]ProcessInfo, error) {
	out, err := exec.Command("tasklist", "/FO", "CSV", "/NH").Output()
	if err != nil {
		return nil, err
	}
	var procs []ProcessInfo
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// CSV: "name","pid",...
		parts := strings.Split(line, ",")
		if len(parts) == 0 {
			continue
		}
		name := strings.Trim(parts[0], `"`)
		procs = append(procs, ProcessInfo{Name: name})
	}
	return procs, nil
}
