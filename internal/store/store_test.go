package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rimgo/internal/rimworld"
)

func setupApp(t *testing.T) (AppPaths, string) {
	t.Helper()
	root := t.TempDir()
	app := AppPaths{DataDir: filepath.Join(root, "app")}
	userData := filepath.Join(root, "userdata")
	if err := os.MkdirAll(filepath.Join(userData, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app, userData
}

const realConfig = `<?xml version='1.0' encoding='UTF-8'?>
<ModsConfigData>
  <version>1.7.5000 rev1275</version>
  <activeMods>
    <li>ludeon.rimworld</li>
    <li>ludeon.rimworld.royalty</li>
    <li>brrainz.harmony</li>
  </activeMods>
  <knownExpansions>
    <li>ludeon.rimworld.royalty</li>
  </knownExpansions>
  <extraNode attr="1">keep</extraNode>
</ModsConfigData>`

func officialMods() []*rimworld.Mod {
	return []*rimworld.Mod{
		{PackageID: "ludeon.rimworld", RawPackageID: "Ludeon.RimWorld", Source: rimworld.SourceLudeon, Name: "Core"},
		{PackageID: "ludeon.rimworld.royalty", RawPackageID: "Ludeon.RimWorld.Royalty", Source: rimworld.SourceLudeon, Name: "Royalty"},
		{PackageID: "brrainz.harmony", Source: rimworld.SourceLocal, Name: "Harmony"},
	}
}

func TestSaveModsConfigHappyPath(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	if err := os.WriteFile(mcPath, []byte(realConfig), 0o640); err != nil {
		t.Fatal(err)
	}
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: officialMods(),
		Active:  []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "brrainz.harmony", "new.mod"},
		Process: &ProcessDetector{ListProcesses: ListProcessNames("bash", "vim")},
	}
	out, err := SaveModsConfig(req)
	if err != nil {
		t.Fatalf("SaveModsConfig: %v", err)
	}
	if !out.Written || out.Backup == nil {
		t.Fatalf("outcome = %+v", out)
	}
	// 保留原权限
	st, err := os.Stat(mcPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o640 {
		t.Errorf("perm = %o, want 640", st.Mode().Perm())
	}
	written, err := rimworld.ReadModsConfig(mcPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(written.ActiveMods, ","); got != "ludeon.rimworld,ludeon.rimworld.royalty,brrainz.harmony,new.mod" {
		t.Errorf("active = %s", got)
	}
	if written.Version != "1.7.5000 rev1275" || len(written.KnownExpansions) != 1 {
		t.Errorf("metadata lost: %+v", written)
	}
	raw, _ := os.ReadFile(mcPath)
	if !strings.Contains(string(raw), `<extraNode attr="1">keep</extraNode>`) {
		t.Errorf("unknown node lost: %s", raw)
	}
	// 备份原样副本
	bdata, err := os.ReadFile(out.Backup.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(bdata) != realConfig {
		t.Errorf("backup not byte-identical")
	}
	if out.Backup.Reason != ReasonBeforeSave {
		t.Errorf("reason = %s", out.Backup.Reason)
	}
	// 没有临时文件残留
	entries, _ := os.ReadDir(filepath.Dir(mcPath))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temp file left: %s", e.Name())
		}
	}
}

func TestSaveRefusesWhenGameRunning(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: officialMods(),
		Active:  []string{"ludeon.rimworld"},
		Process: &ProcessDetector{ListProcesses: ListProcessNames("RimWorld", "bash")},
	}
	_, err := SaveModsConfig(req)
	if !errors.Is(err, ErrGameRunning) {
		t.Fatalf("err = %v, want ErrGameRunning", err)
	}
	got, _ := os.ReadFile(mcPath)
	if string(got) != realConfig {
		t.Error("file changed despite game running")
	}
	backups, _ := ListBackups(app)
	if len(backups) != 0 {
		t.Errorf("backup created despite refusal: %v", backups)
	}
}

func TestSaveProcessDetectionUncertainNeedsConfirm(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: officialMods(),
		Active:  []string{"ludeon.rimworld"},
		Process: &ProcessDetector{ListProcesses: func() ([]ProcessInfo, error) { return nil, errors.New("权限不足") }},
	}
	_, err := SaveModsConfig(req)
	if !errors.Is(err, ErrNeedConfirm) {
		t.Fatalf("err = %v, want ErrNeedConfirm", err)
	}
	req.ConfirmProcessUncertain = true
	out, err := SaveModsConfig(req)
	if err != nil {
		t.Fatalf("confirmed save failed: %v", err)
	}
	if !out.Written || !out.ProcessUncertain {
		t.Errorf("outcome = %+v", out)
	}
}

func TestSaveOfficialContentCheckNeedsConfirm(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	// 只有本地同 packageId 模组，不能替代官方内容
	mods := []*rimworld.Mod{
		{PackageID: "ludeon.rimworld", Source: rimworld.SourceLocal},
	}
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: mods,
		Active:  []string{"ludeon.rimworld"},
		Process: &ProcessDetector{ListProcesses: ListProcessNames()},
	}
	out, err := SaveModsConfig(req)
	if !errors.Is(err, ErrNeedConfirm) {
		t.Fatalf("err = %v, want ErrNeedConfirm", err)
	}
	if out.OfficialCheck.OK || len(out.OfficialCheck.Missing) == 0 {
		t.Errorf("official check = %+v", out.OfficialCheck)
	}
	// 默认取消：文件未变
	got, _ := os.ReadFile(mcPath)
	if string(got) != realConfig {
		t.Error("file changed without confirmation")
	}
	// 确认仍然保存：不自动补回 Core 或 DLC
	req.ConfirmOfficial = true
	req.Active = []string{"brrainz.harmony"}
	out, err = SaveModsConfig(req)
	if err != nil {
		t.Fatalf("confirmed save: %v", err)
	}
	written, _ := rimworld.ReadModsConfig(mcPath)
	if strings.Join(written.ActiveMods, ",") != "brrainz.harmony" {
		t.Errorf("active = %v", written.ActiveMods)
	}
}

func TestSaveMissingModsConfigNeedsConfirmAndCreates(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: officialMods(),
		GameVersion:     "1.7.5041 rev1065",
		KnownExpansions: []string{"ludeon.rimworld.royalty"},
		Active:          []string{"ludeon.rimworld", "ludeon.rimworld.royalty"},
		Process:         &ProcessDetector{ListProcesses: ListProcessNames()},
	}
	out, err := SaveModsConfig(req)
	if !errors.Is(err, ErrNeedConfirm) {
		t.Fatalf("err = %v, want ErrNeedConfirm", err)
	}
	if !out.OfficialCheck.ConfigMissing {
		t.Errorf("check = %+v", out.OfficialCheck)
	}
	if _, err := os.Stat(mcPath); !os.IsNotExist(err) {
		t.Fatal("ModsConfig.xml should not be created without confirmation")
	}
	req.ConfirmOfficial = true
	out, err = SaveModsConfig(req)
	if err != nil {
		t.Fatalf("confirmed create: %v", err)
	}
	if out.Backup != nil {
		t.Errorf("no backup should be created when original missing: %+v", out.Backup)
	}
	written, err := rimworld.ReadModsConfig(mcPath)
	if err != nil {
		t.Fatal(err)
	}
	if written.Version != "1.7.5041 rev1065" || strings.Join(written.KnownExpansions, ",") != "ludeon.rimworld.royalty" {
		t.Errorf("created config = %+v", written)
	}
}

func TestListDeleteAndPruneBackups(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	for i := 0; i < 4; i++ {
		req := SaveRequest{
			App: app, ModsConfigPath: mcPath, Mods: officialMods(),
			Active: []string{"ludeon.rimworld"}, KeepBackups: 2,
			Process: &ProcessDetector{ListProcesses: ListProcessNames()},
		}
		if _, err := SaveModsConfig(req); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	backups, err := ListBackups(app)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 2 {
		t.Fatalf("backups = %d, want 2: %+v", len(backups), backups)
	}
	if backups[0].Reason != ReasonBeforeSave {
		t.Errorf("reason = %s", backups[0].Reason)
	}
	// 删除一个
	if err := DeleteBackup(app, backups[0].Name); err != nil {
		t.Fatal(err)
	}
	// 防止路径穿越
	if err := DeleteBackup(app, "../config.json"); err == nil {
		t.Error("path traversal should fail")
	}
	backups, _ = ListBackups(app)
	if len(backups) != 1 {
		t.Errorf("after delete = %d", len(backups))
	}
}

func TestRestoreBackup(t *testing.T) {
	app, userData := setupApp(t)
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	req := SaveRequest{
		App: app, ModsConfigPath: mcPath, Mods: officialMods(),
		Active:  []string{"ludeon.rimworld", "brrainz.harmony"},
		Process: &ProcessDetector{ListProcesses: ListProcessNames()},
	}
	out, err := SaveModsConfig(req)
	if err != nil {
		t.Fatal(err)
	}
	origBackup := out.Backup
	// 游戏运行时拒绝恢复
	req.Process = &ProcessDetector{ListProcesses: ListProcessNames("RimWorldLinux")}
	if _, err := RestoreBackup(req, origBackup.Name); !errors.Is(err, ErrGameRunning) {
		t.Fatalf("restore while running err = %v", err)
	}
	req.Process = &ProcessDetector{ListProcesses: ListProcessNames()}
	restoreOut, err := RestoreBackup(req, origBackup.Name)
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if !restoreOut.Written || restoreOut.Backup == nil || restoreOut.Backup.Reason != ReasonBeforeRestore {
		t.Errorf("restore outcome = %+v", restoreOut)
	}
	written, _ := rimworld.ReadModsConfig(mcPath)
	if got := strings.Join(written.ActiveMods, ","); got != "ludeon.rimworld,ludeon.rimworld.royalty,brrainz.harmony" {
		t.Errorf("restored active = %s", got)
	}
	// 恢复的是整个 ModsConfig.xml，不只是 activeMods
	raw, _ := os.ReadFile(mcPath)
	if !strings.Contains(string(raw), `<extraNode attr="1">keep</extraNode>`) {
		t.Errorf("restored content = %s", raw)
	}
}

func TestProcessMatchNames(t *testing.T) {
	names := []string{
		"RimWorld", "RimWorldLinux", "RimWorldLinux.x86_64", "RimWorldMac",
		"RimWorld.exe", "RimWorldWin64.exe", "RimWorldWin.exe",
	}
	for _, n := range names {
		if !matchGameProcess(ProcessInfo{Name: n}) {
			t.Errorf("should match %s", n)
		}
	}
	if !matchGameProcess(ProcessInfo{Name: "mono", Cmdline: "mono /game/RimWorldLinux_Data/Managed/RimWorld.dll"}) {
		t.Error("dll cmdline should match")
	}
	if matchGameProcess(ProcessInfo{Name: "bash", Cmdline: "bash rimworld_backup_script.sh"}) {
		t.Errorf("unrelated should not match")
	}
	res := CheckGameProcess(&ProcessDetector{ListProcesses: func() ([]ProcessInfo, error) { return nil, errors.New("boom") }})
	if !res.Uncertain || res.Running {
		t.Errorf("uncertain result = %+v", res)
	}
	res = CheckGameProcess(&ProcessDetector{ListProcesses: ListProcessNames("foo", "RimWorld")})
	if !res.Running || len(res.Matches) != 1 {
		t.Errorf("running result = %+v", res)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	cfg, found, err := LoadConfig(path)
	if err != nil || found || cfg.Language != "zh-CN" || cfg.BackupsToKeep != 30 {
		t.Fatalf("default config = %+v found=%v err=%v", cfg, found, err)
	}
	cfg.Paths.GameDir = "/game"
	cfg.LastPort = 12345
	cfg.FirstRunDone = true
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	cfg2, found, err := LoadConfig(path)
	if err != nil || !found || cfg2.Paths.GameDir != "/game" || cfg2.LastPort != 12345 {
		t.Fatalf("loaded = %+v found=%v err=%v", cfg2, found, err)
	}
	// 未知字段保留
	raw, _ := os.ReadFile(path)
	raw = []byte(strings.Replace(string(raw), `"language": "zh-CN"`, `"language": "zh-CN", "futureField": {"a": 1}`, 1))
	os.WriteFile(path, raw, 0o644)
	cfg3, _, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg3
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "futureField") {
		t.Error("unknown field should stay in file untouched")
	}
}

func TestCheckOfficialContentInternal(t *testing.T) {
	app, userData := setupApp(t)
	_ = app
	mcPath := ModsConfigPath(userData)
	os.WriteFile(mcPath, []byte(realConfig), 0o644)
	// 有 Core 和 Royalty 时通过
	mods := []*rimworld.Mod{
		{PackageID: "ludeon.rimworld", Source: rimworld.SourceLudeon},
		{PackageID: "ludeon.rimworld.royalty", Source: rimworld.SourceLudeon},
	}
	res := CheckOfficialContent(mcPath, []string{"ludeon.rimworld", "ludeon.rimworld.royalty"}, mods)
	if !res.OK {
		t.Errorf("check = %+v", res)
	}
	// 缺失已启用的官方 DLC
	mods2 := []*rimworld.Mod{{PackageID: "ludeon.rimworld", Source: rimworld.SourceLudeon}}
	res = CheckOfficialContent(mcPath, []string{"ludeon.rimworld", "ludeon.rimworld.royalty"}, mods2)
	if res.OK || len(res.Missing) != 1 || res.Missing[0] != "ludeon.rimworld.royalty" {
		t.Errorf("check = %+v", res)
	}
}
