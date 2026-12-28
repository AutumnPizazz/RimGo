package scan

import (
	"runtime"
	"strings"
)

func platformName() Platform {
	switch {
	case strings.Contains(strings.ToLower(runtime.GOOS), "windows"):
		return PlatformWindows
	case strings.Contains(strings.ToLower(runtime.GOOS), "darwin"):
		return PlatformDarwin
	}
	return PlatformLinux
}
