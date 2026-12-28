package scan

import (
	"os"
	"path/filepath"
	"testing"
)

// 开发机当前探测得到的路径应与文档一致，并校验关键结构。
func TestProbeLinuxRealMachinePaths(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := os.Stat("/mnt/SSD-C/SteamLibrary"); err != nil {
		t.Skip("开发机没有第二个 Steam 库")
	}
	res := Probe(DefaultEnv())
	if len(res.SteamRoots) == 0 || len(res.SteamLibs) < 2 {
		t.Skipf("当前环境不符合开发机特征: roots=%d libs=%d", len(res.SteamRoots), len(res.SteamLibs))
	}
	if filepath.Base(res.Chosen.GameDir) != "RimWorld" {
		t.Errorf("gameDir = %s", res.Chosen.GameDir)
	}
	if res.Chosen.GameVersion == "" {
		t.Error("game version missing")
	}
	if res.Chosen.LocalModsDir != filepath.Join(res.Chosen.GameDir, "Mods") {
		t.Errorf("local mods dir = %s", res.Chosen.LocalModsDir)
	}
	if res.Chosen.UserDataDir == "" {
		t.Error("user data dir missing")
	}
}

// 验证旧版 libraryfolders.vdf（纯数字键）与新版共存时不会误解析 apps 中的数字。
func TestParseLibraryFoldersIgnoresAppValues(t *testing.T) {
	vdf := `"libraryfolders"
{
	"0" { "path" "/steam" "apps" { "294100" "994820126" } }
}`
	libs := parseLibraryFolders([]byte(vdf))
	if len(libs) != 1 || libs[0] != "/steam" {
		t.Fatalf("new format libs = %v", libs)
	}
	// 只有旧版结构且混有 apps 中的纯数字值
	old := `"LibraryFolders"
{
	"1"		"/mnt/a"
	"294100" "994820126"
	"2"		"/mnt/b"
}`
	libs = parseLibraryFolders([]byte(old))
	if len(libs) != 2 {
		t.Fatalf("old format libs = %v", libs)
	}
	for _, l := range libs {
		if !filepath.IsAbs(l) {
			t.Errorf("non-path lib entry: %s", l)
		}
	}
}
