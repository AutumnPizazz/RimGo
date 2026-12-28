//go:build !windows

package scan

func defaultReadRegistry(hive, key, value string) (string, bool)  { return "", false }
func defaultReadRegistrySubtree(hive, key, value string) []string { return nil }
