package scan

import (
	"path/filepath"
	"strings"
	"testing"
)

// 用假注册表验证 Windows 下 GOG Galaxy 的注册表路径探测与 Heroic 安装记录。
func TestProbeWindowsStandaloneSources(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "Users", "u")

	// GOG Galaxy 注册表子键返回的安装路径（只返回一个，验证回调被使用）
	gogGame := filepath.Join(root, "GOG Games", "RimWorld")
	makeGameDir(t, gogGame)

	// Heroic GOG 安装记录
	heroicGame := filepath.Join(root, "heroic", "RimWorld")
	makeGameDir(t, heroicGame)
	writeFile(t, filepath.Join(home, "AppData", "Roaming", "heroic", "gog_store", "installed.json"),
		`{"games":[{"install_path":"`+strings.ReplaceAll(heroicGame, "/", `\/`)+`"}]}`)

	// 浅层搜索：~/GOG Games 下还有一个游戏目录
	shallow := filepath.Join(home, "GOG Games", "RimWorld")
	makeGameDir(t, shallow)

	var queried []string
	env := &Env{
		Platform: PlatformWindows,
		Home:     home,
		Getenv:   func(string) string { return "" },
		ReadRegistry: func(hive, key, value string) (string, bool) {
			queried = append(queried, hive+"|"+key+"|"+value)
			if hive == "HKLM" && strings.Contains(key, "GOG.com") && value == "path" {
				return gogGame, true
			}
			return "", false
		},
	}
	res := Probe(env)
	found := map[string]bool{}
	for _, g := range res.GameDirs {
		found[filepath.Clean(g.Path)] = true
	}
	for _, want := range []string{gogGame, heroicGame, shallow} {
		if !found[filepath.Clean(want)] {
			t.Errorf("missing standalone game dir %s; got %+v", want, res.GameDirs)
		}
	}
	if len(queried) == 0 {
		t.Error("registry callback was not used")
	}
	hasGog := false
	for _, q := range queried {
		if strings.Contains(q, "GOG.com") {
			hasGog = true
		}
	}
	if !hasGog {
		t.Errorf("GOG registry key not queried: %v", queried)
	}
}

// 验证 macOS Applications 目录下有界浅层搜索 .app 包。
func TestDarwinAppValidation(t *testing.T) {
	root := t.TempDir()
	// 构造一个带 Contents 的假 RimWorld .app 包（校验要求存在 Contents/，且需要 Data/ 通过 validate）
	app := filepath.Join(root, "Apps", "RimWorld.app")
	makeGameDir(t, app)
	if err := mkdirAll(filepath.Join(app, "Contents")); err != nil {
		t.Fatal(err)
	}
	// 通过不在 /Applications 的真实路径无法直接探到（硬编码系统路径），这里直接验证候选校验逻辑。
	if _, ok := validateGameDir(app, PlatformDarwin); !ok {
		t.Fatalf("darwin .app with Contents and Data should validate")
	}
	// 缺少 Contents 的 .app 不通过校验
	bad := filepath.Join(root, "Apps", "RimWorldBad.app")
	makeGameDir(t, bad)
	if _, ok := validateGameDir(bad, PlatformDarwin); ok {
		t.Errorf("darwin .app without Contents should fail validation")
	}
}
