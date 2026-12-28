//go:build !windows

package store

func listWindowsProcesses() ([]ProcessInfo, error) { return nil, errUnsupportedPlatform }
