package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeGameDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "Data"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "Version.txt"), "1.7.5041 rev1065\n")
	if err := os.MkdirAll(filepath.Join(dir, "Mods"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestParseLibraryFolders(t *testing.T) {
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"/home/u/.local/share/Steam"
		"label"		""
	}
	"1"
	{
		"path"		"/mnt/SSD-C/SteamLibrary"
		"apps" { "294100" "123" }
	}
}`
	libs := parseLibraryFolders([]byte(vdf))
	if len(libs) != 2 || libs[1] != "/mnt/SSD-C/SteamLibrary" {
		t.Fatalf("libs = %v", libs)
	}
	old := `"LibraryFolders"
{
	"1"		"/mnt/data/Steam"
	"2"		"C:\\Steam"
}`
	libs = parseLibraryFolders([]byte(old))
	if len(libs) != 2 || libs[0] != "/mnt/data/Steam" || !strings.HasSuffix(libs[1], "Steam") {
		t.Fatalf("old libs = %v", libs)
	}
}

func TestProbeLinuxFixture(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	lib1 := filepath.Join(home, ".local", "share", "Steam")
	lib2 := filepath.Join(root, "SSDLib")
	makeGameDir(t, filepath.Join(lib2, "steamapps", "common", "RimWorld"))
	writeFile(t, filepath.Join(lib1, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0"
	{
		"path"		"`+lib1+`"
	}
	"1"
	{
		"path"		"`+lib2+`"
	}
}`)
	// 库2 有工坊目录
	ws := filepath.Join(lib2, "steamapps", "workshop", "content", "294100", "123456")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	// 用户数据目录（普通）
	userData := filepath.Join(home, ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios")
	writeFile(t, filepath.Join(userData, "Config", "ModsConfig.xml"), `<ModsConfigData/>`)
	// Proton 前缀候选也存在但不含 ModsConfig.xml，优先级应低于默认目录（默认目录有配置）。
	env := &Env{Platform: PlatformLinux, Home: home, Getenv: func(string) string { return "" }}
	res := Probe(env)
	if len(res.SteamRoots) != 1 {
		t.Fatalf("steam roots = %+v", res.SteamRoots)
	}
	if len(res.SteamLibs) != 2 {
		t.Fatalf("steam libs = %+v", res.SteamLibs)
	}
	if len(res.GameDirs) != 1 || res.Chosen.GameDir != filepath.Join(lib2, "steamapps", "common", "RimWorld") {
		t.Fatalf("game dirs = %+v chosen=%q", res.GameDirs, res.Chosen.GameDir)
	}
	if res.Chosen.GameVersion != "1.7.5041 rev1065" {
		t.Errorf("version = %q", res.Chosen.GameVersion)
	}
	if res.Chosen.LocalModsDir != filepath.Join(res.Chosen.GameDir, "Mods") {
		t.Errorf("local mods = %q", res.Chosen.LocalModsDir)
	}
	if len(res.Chosen.WorkshopDirs) != 1 || res.Chosen.WorkshopDirs[0] != filepath.Join(lib2, "steamapps", "workshop", "content", "294100") {
		t.Errorf("workshop = %v", res.Chosen.WorkshopDirs)
	}
	if res.Chosen.UserDataDir != userData {
		t.Errorf("user data = %q", res.Chosen.UserDataDir)
	}
}

func TestProbeProtonUserData(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	lib := filepath.Join(home, ".local", "share", "Steam")
	makeGameDir(t, filepath.Join(lib, "steamapps", "common", "RimWorld"))
	writeFile(t, filepath.Join(lib, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+lib+`" }
}`)
	proton := filepath.Join(lib, "steamapps", "compatdata", "294100", "pfx", "drive_c", "users", "steamuser", "AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")
	writeFile(t, filepath.Join(proton, "Config", "ModsConfig.xml"), `<ModsConfigData/>`)
	env := &Env{Platform: PlatformLinux, Home: home, Getenv: func(string) string { return "" }}
	res := Probe(env)
	if res.Chosen.UserDataDir != proton {
		t.Fatalf("chosen user data = %q, want %q", res.Chosen.UserDataDir, proton)
	}
}

func TestProbeWindowsFixture(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "Users", "u")
	steamRoot := filepath.Join(root, "ProgramFiles", "Steam")
	lib := filepath.Join(root, "D", "SteamLibrary")
	writeFile(t, filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+steamRoot+`" }
	"1" { "path" "`+lib+`" }
}`)
	makeGameDir(t, filepath.Join(lib, "steamapps", "common", "RimWorld"))
	writeFile(t, filepath.Join(lib, "steamapps", "workshop", "content", "294100", "1", "About", "About.xml"), `<ModMetaData/>`)
	userData := filepath.Join(home, "AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")
	writeFile(t, filepath.Join(userData, "Config", "ModsConfig.xml"), `<ModsConfigData/>`)
	env := &Env{
		Platform: PlatformWindows,
		Home:     home,
		Getenv: func(key string) string {
			if key == "ProgramFiles(x86)" {
				return filepath.Join(root, "ProgramFiles")
			}
			return ""
		},
		ReadRegistry: func(hive, key, value string) (string, bool) {
			if hive == "HKCU" && strings.Contains(key, "Valve") && value == "SteamPath" {
				return steamRoot, true
			}
			return "", false
		},
	}
	res := Probe(env)
	if len(res.GameDirs) != 1 || res.Chosen.GameDir != filepath.Join(lib, "steamapps", "common", "RimWorld") {
		t.Fatalf("game dirs = %+v", res.GameDirs)
	}
	if len(res.Chosen.WorkshopDirs) != 1 || !strings.HasSuffix(res.Chosen.WorkshopDirs[0], filepath.Join("steamapps", "workshop", "content", "294100")) {
		t.Errorf("workshop = %v", res.Chosen.WorkshopDirs)
	}
	if res.Chosen.UserDataDir != userData {
		t.Errorf("user data = %q", res.Chosen.UserDataDir)
	}
}

func TestProbeDarwinFixture(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	steam := filepath.Join(home, "Library", "Application Support", "Steam")
	writeFile(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+steam+`" }
}`)
	game := filepath.Join(steam, "steamapps", "common", "RimWorld")
	makeGameDir(t, game)
	userData := filepath.Join(home, "Library", "Application Support", "Ludeon Studios", "RimWorld")
	writeFile(t, filepath.Join(userData, "Config", "ModsConfig.xml"), `<ModsConfigData/>`)
	env := &Env{Platform: PlatformDarwin, Home: home, Getenv: func(string) string { return "" }}
	res := Probe(env)
	if res.Chosen.UserDataDir != userData {
		t.Fatalf("user data = %q, want %q", res.Chosen.UserDataDir, userData)
	}
}

func TestProbeStandaloneBoundedSearchAndHeroic(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	// Heroic GOG 安装
	gogGame := filepath.Join(root, "gog", "RimWorld")
	makeGameDir(t, gogGame)
	heroicDir := filepath.Join(home, ".config", "heroic", "gog_store")
	writeFile(t, filepath.Join(heroicDir, "installed.json"), `[{"app_name":"rimworld","install_path":"`+strings.ReplaceAll(gogGame, "/", `\/`)+`"}]`)
	// 标准目录浅层：~/Games/RimWorld
	shallowGame := filepath.Join(home, "Games", "RimWorld")
	makeGameDir(t, shallowGame)
	// 隐藏目录与符号链接不探测
	hidden := filepath.Join(home, "Games", ".hidden", "RimWorld")
	makeGameDir(t, hidden)
	linkBase := filepath.Join(home, "Games", "linked")
	if err := os.Symlink(filepath.Join(root, "gog"), linkBase); err != nil {
		t.Skip("无法创建符号链接")
	}
	env := &Env{Platform: PlatformLinux, Home: home, Getenv: func(string) string { return "" }}
	res := Probe(env)
	found := map[string]bool{}
	for _, g := range res.GameDirs {
		found[filepath.Clean(g.Path)] = true
	}
	for _, want := range []string{gogGame, shallowGame} {
		if !found[filepath.Clean(want)] {
			t.Errorf("missing standalone candidate %s; got %+v", want, res.GameDirs)
		}
	}
	if found[filepath.Clean(hidden)] {
		t.Error("hidden directory should not be probed")
	}
	if len(res.Chosen.WorkshopDirs) != 0 {
		t.Errorf("workshop dirs should be empty: %v", res.Chosen.WorkshopDirs)
	}
}

func TestProbeRealMachine(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("只在 Linux 开发机跑真实探测测试")
	}
	if testing.Short() {
		t.Skip("short mode")
	}
	res := Probe(DefaultEnv())
	t.Logf("steam roots: %+v", res.SteamRoots)
	t.Logf("steam libs: %+v", res.SteamLibs)
	t.Logf("game dirs: %+v", res.GameDirs)
	t.Logf("workshop dirs: %+v", res.WorkshopDirs)
	t.Logf("user data dirs: %+v", res.UserDataDirs)
	t.Logf("chosen: %+v notes=%v", res.Chosen, res.Notes)
	if len(res.SteamLibs) == 0 {
		t.Skip("开发机没有 Steam 数据")
	}
	if res.Chosen.GameDir == "" || res.Chosen.GameVersion == "" {
		t.Errorf("未探测到游戏目录")
	}
	if res.Chosen.UserDataDir == "" {
		t.Errorf("未探测到用户数据目录")
	}
}

func TestProbeLinuxExtraSteamRootsAndFlatpak(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	// Flatpak Steam 根 + unity3d 配置目录
	flatpakRoot := filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam")
	game := filepath.Join(flatpakRoot, "steamapps", "common", "RimWorld")
	makeGameDir(t, game)
	writeFile(t, filepath.Join(flatpakRoot, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+flatpakRoot+`" }
}`)
	flatpakUserData := filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", "config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios")
	writeFile(t, filepath.Join(flatpakUserData, "Config", "ModsConfig.xml"), `<ModsConfigData/>`)
	// Snap 根也存在但没有游戏
	snapRoot := filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam")
	if err := os.MkdirAll(snapRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	env := &Env{Platform: PlatformLinux, Home: home, Getenv: func(key string) string {
		if key == "XDG_DATA_HOME" {
			return filepath.Join(root, "xdg")
		}
		return ""
	}}
	res := Probe(env)
	if res.Chosen.GameDir != game {
		t.Errorf("game dir = %q, want Flatpak 内游戏", res.Chosen.GameDir)
	}
	if res.Chosen.UserDataDir != flatpakUserData {
		t.Errorf("user data = %q, want Flatpak 配置目录", res.Chosen.UserDataDir)
	}
	foundSnap := false
	for _, r := range res.SteamRoots {
		if r.Path == snapRoot {
			foundSnap = true
		}
	}
	if !foundSnap {
		t.Errorf("snap root not probed: %+v", res.SteamRoots)
	}
}

func TestProbeWindowsRegistryInstallPathVariants(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "Users", "u")
	steamRoot := filepath.Join(root, "SteamInstall")
	makeGameDir(t, filepath.Join(steamRoot, "steamapps", "common", "RimWorld"))
	writeFile(t, filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+steamRoot+`" }
}`)
	// SteamPath 查不到，但 HKLM InstallPath 能查到
	env := &Env{
		Platform: PlatformWindows,
		Home:     home,
		Getenv:   func(string) string { return "" },
		ReadRegistry: func(hive, key, value string) (string, bool) {
			if hive == "HKLM" && strings.Contains(key, "WOW6432Node") && value == "InstallPath" {
				return steamRoot, true
			}
			return "", false
		},
	}
	res := Probe(env)
	if res.Chosen.GameDir != filepath.Join(steamRoot, "steamapps", "common", "RimWorld") {
		t.Errorf("game dir = %q", res.Chosen.GameDir)
	}
}

func TestProbeLinuxXDGDataHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	xdg := filepath.Join(root, "xdg")
	steam := filepath.Join(xdg, "Steam")
	makeGameDir(t, filepath.Join(steam, "steamapps", "common", "RimWorld"))
	writeFile(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+steam+`" }
}`)
	env := &Env{Platform: PlatformLinux, Home: home, Getenv: func(key string) string {
		if key == "XDG_DATA_HOME" {
			return xdg
		}
		return ""
	}}
	res := Probe(env)
	if len(res.GameDirs) != 1 || filepath.Base(res.Chosen.GameDir) != "RimWorld" {
		t.Errorf("game dirs = %+v", res.GameDirs)
	}
}
