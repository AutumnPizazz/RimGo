//go:build darwin

package store

import (
	"os/exec"
	"strings"
)

func listDarwinProcesses() ([]ProcessInfo, error) {
	out, err := exec.Command("pgrep", "-l", "").Output()
	if err != nil {
		return nil, err
	}
	var procs []ProcessInfo
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		procs = append(procs, ProcessInfo{Name: fields[1]})
	}
	return procs, nil
}
