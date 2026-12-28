//go:build !darwin

package store

func listDarwinProcesses() ([]ProcessInfo, error) { return nil, errUnsupportedPlatform }
