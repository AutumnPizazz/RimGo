package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeAbout(t *testing.T, dir, content string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "About", "About.xml"), content)
}

func TestScanFixtures(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	makeGameDir(t, game)
	// 官方模块（其中一个只有 About.xml.disabled）
	writeAbout(t, filepath.Join(game, "Data", "Core"), `<ModMetaData><packageId>Ludeon.RimWorld</packageId><author>Ludeon Studios</author></ModMetaData>`)
	if err := os.Remove(filepath.Join(game, "Data", "Core", "About", "About.xml")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(game, "Data", "Core", "About", "About.xml.disabled"), `<ModMetaData><packageId>Ludeon.RimWorld</packageId><author>Ludeon Studios</author></ModMetaData>`)
	// 官方 ExpansionDefs 兜底描述
	writeFile(t, filepath.Join(game, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"), `<Defs>
  <ExpansionDef><defName>Core</defName><label>Core</label><description>Core RimWorld content.</description><linkedMod>Ludeon.RimWorld</linkedMod></ExpansionDef>
  <ExpansionDef><defName>Royalty</defName><label>Royalty</label><description>Royalty desc</description><linkedMod>Ludeon.RimWorld.Royalty</linkedMod></ExpansionDef>
</Defs>`)
	writeFile(t, filepath.Join(game, "Data", "Royalty", "About", "About.xml.disabled"), `<ModMetaData><packageId>Ludeon.RimWorld.Royalty</packageId><author>Ludeon Studios</author></ModMetaData>`)

	// 本地模组夹具：依赖、替代依赖、冲突、环、旧式 ID、无版本、损坏 XML、非模组目录
	local := filepath.Join(game, "Mods")
	writeAbout(t, filepath.Join(local, "DepBase"), `<ModMetaData><packageId>test.dep</packageId><name>Dep</name><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "Framework"), `<ModMetaData><packageId>test.framework</packageId><name>FW</name>
  <modDependencies><li><packageId>test.dep</packageId></li></modDependencies>
  <loadAfter><li>test.a</li></loadAfter></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "AltMod"), `<ModMetaData><packageId>test.alt</packageId><name>Alt</name>
  <modDependencies><li><packageId>test.missing</packageId><alternativePackageIds><li>test.dep</li></alternativePackageIds></li></modDependencies>
  <incompatibleWith><li>test.alt</li><li>test.alt2</li></incompatibleWith>
  <supportedVersions><li>1.6</li></supportedVersions></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "CycleA"), `<ModMetaData><packageId>test.a</packageId><name>A</name><loadAfter><li>test.b</li></loadAfter></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "CycleB"), `<ModMetaData><packageId>test.b</packageId><name>B</name><loadAfter><li>test.a</li></loadAfter></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "Legacy"), `<ModMetaData><author>Old Author</author><name>Legacy Mod</name><description>Some description text</description></ModMetaData>`)
	writeAbout(t, filepath.Join(local, "NoVersion"), `<ModMetaData><packageId>test.noversion</packageId><name>NV</name></ModMetaData>`)
	writeFile(t, filepath.Join(local, "Broken", "About", "About.xml"), `<ModMetaData><packageId>x`)
	// 场景模组（只有 .rsc）应被忽略
	writeFile(t, filepath.Join(local, "Scenario", "scenario.rsc"), "rsc")
	if err := os.MkdirAll(filepath.Join(local, "EmptyDir"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 工坊模组 + LoadFolders
	ws := filepath.Join(root, "workshop")
	wsMod := filepath.Join(ws, "3153539856")
	writeAbout(t, wsMod, `<ModMetaData><packageId>test.ws</packageId><name>WS</name><modDependenciesByVersion><v1.7><li><packageId>test.dep</packageId></li></v1.7></modDependenciesByVersion></ModMetaData>`)
	writeFile(t, filepath.Join(wsMod, "LoadFolders.xml"), `<?xml version="1.0"?><loadFolders><v1.7><li>/</li><li>1.7</li></v1.7></loadFolders>`)
	writeFile(t, filepath.Join(wsMod, "About", "Preview.png"), "png")
	// 非数字目录忽略
	writeAbout(t, filepath.Join(ws, "notnum"), `<ModMetaData><packageId>test.ignored</packageId></ModMetaData>`)

	res := Scan(ScanInput{GameDirs: []string{game}, LocalModDirs: []string{local}, WorkshopDirs: []string{ws}})
	byID := map[string]*Mod{}
	for _, m := range res.Mods {
		if m.PackageID != "" {
			byID[m.PackageID] = m
		}
	}
	if len(byID["test.dep"].SupportedVersions) != 1 {
		t.Error("dep metadata wrong")
	}
	fw := byID["test.framework"]
	if fw == nil || len(fw.Dependencies) != 1 || fw.Dependencies[0].PackageID != "test.dep" {
		t.Fatalf("framework parsed wrong: %+v", fw)
	}
	alt := byID["test.alt"]
	if alt == nil || len(alt.Dependencies) != 1 || len(alt.Dependencies[0].AlternativeIDs) != 1 {
		t.Fatalf("alt deps = %+v", alt)
	}
	if len(alt.IncompatibleWith) != 2 {
		t.Errorf("incompatible = %v", alt.IncompatibleWith)
	}
	if byID["test.a"] == nil || len(byID["test.a"].LoadAfter) != 1 || byID["test.a"].LoadAfter[0] != "test.b" {
		t.Errorf("cycle A = %+v", byID["test.a"])
	}
	var legacy *Mod
	for _, m := range res.Mods {
		if m.LegacyID {
			legacy = m
		}
	}
	if legacy == nil || legacy.Name != "Legacy Mod" {
		t.Errorf("legacy mod not found: %+v", legacy)
	}
	nv := byID["test.noversion"]
	if nv == nil || nv.HasSupportedVersions {
		t.Errorf("noversion = %+v", nv)
	}
	// 损坏模组以 unparseable 保留
	unparseable := 0
	for _, m := range res.Mods {
		if m.Unparseable {
			unparseable++
			if m.UnparseableCause == "" {
				t.Error("unparseable mod missing cause")
			}
		}
	}
	if unparseable != 1 {
		t.Errorf("unparseable count = %d; mods=%+v", unparseable, res.Mods)
	}
	// 场景模组和空目录、非数字工坊目录都不出现
	for _, m := range res.Mods {
		if m.PackageID == "test.ignored" {
			t.Error("non-numeric workshop dir should be ignored")
		}
		if filepath.Base(m.Path) == "Scenario" || filepath.Base(m.Path) == "EmptyDir" {
			t.Errorf("unexpected mod dir: %s", m.Path)
		}
	}
	// 官方模块
	core := byID["ludeon.rimworld"]
	if core == nil || !core.Disabled || core.Source != SourceLudeon {
		t.Errorf("core = %+v", core)
	}
	if core != nil && (!core.HasSupportedVersions || len(core.SupportedVersions) != 1 || core.SupportedVersions[0] != "1.7") {
		t.Errorf("core supported versions = %+v", core)
	}
	if core != nil && core.Description != "Core RimWorld content." && core.Description == "" {
		t.Errorf("core description fallback failed: %+v", core)
	}
	// 工坊模块
	wsM := byID["test.ws"]
	if wsM == nil || wsM.WorkshopID != "3153539856" || wsM.Source != SourceSteamWorkshop {
		t.Fatalf("workshop mod = %+v", wsM)
	}
	if !wsM.HasLoadFolders || !wsM.Has17Content || !wsM.Has17Block {
		t.Errorf("load folders fields = %+v", wsM)
	}
	if wsM.PreviewPath == "" {
		t.Error("preview path missing")
	}
	// dependenciesByVersion 生效
	if len(wsM.Dependencies) != 1 || wsM.Dependencies[0].PackageID != "test.dep" {
		t.Errorf("byVersion deps = %+v", wsM.Dependencies)
	}
}

func TestScanOfficialWithoutAboutUsesExpansionDefs(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	makeGameDir(t, game)
	if err := os.MkdirAll(filepath.Join(game, "Data", "Core", "About"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 缺失 name/description 的官方 About.xml
	writeFile(t, filepath.Join(game, "Data", "Core", "About", "About.xml.disabled"), `<ModMetaData><packageId>Ludeon.RimWorld</packageId><author>Ludeon Studios</author></ModMetaData>`)
	writeFile(t, filepath.Join(game, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"), `<Defs>
  <ExpansionDef><label>Core</label><description>Core desc</description><linkedMod>Ludeon.RimWorld</linkedMod></ExpansionDef>
</Defs>`)
	res := Scan(ScanInput{GameDirs: []string{game}})
	if len(res.Mods) != 1 {
		t.Fatalf("mods = %+v", res.Mods)
	}
	m := res.Mods[0]
	if m.Name != "Core" || m.Description != "Core desc" || !m.Disabled {
		t.Errorf("fallback metadata = %+v", m)
	}
	if !m.HasSupportedVersions || len(m.SupportedVersions) != 1 || m.SupportedVersions[0] != "1.7" {
		t.Errorf("fallback official supported versions = %+v", m)
	}
}

func TestScanBrokenOfficialFallsBackToExpansionDefs(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	makeGameDir(t, game)
	writeFile(t, filepath.Join(game, "Data", "Core", "About", "About.xml"), `<ModMetaData><broken`)
	writeFile(t, filepath.Join(game, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"), `<Defs>
  <ExpansionDef><label>Core</label><description>Core desc</description><linkedMod>Ludeon.RimWorld</linkedMod></ExpansionDef>
</Defs>`)
	res := Scan(ScanInput{GameDirs: []string{game}})
	if len(res.Mods) != 1 {
		t.Fatalf("mods = %+v", res.Mods)
	}
	m := res.Mods[0]
	if m.PackageID != "ludeon.rimworld" || !m.Unparseable || m.Name != "Core" {
		t.Errorf("broken official fallback = %+v", m)
	}
}

func TestScanRealGame(t *testing.T) {
	if runtime.GOOS != "linux" || testing.Short() {
		t.Skip("只在 Linux 开发机跑真实扫描")
	}
	probe := Probe(DefaultEnv())
	if probe.Chosen.GameDir == "" {
		t.Skip("未探测到游戏目录")
	}
	res := Scan(ScanInput{
		GameDirs:     []string{probe.Chosen.GameDir},
		LocalModDirs: []string{probe.Chosen.LocalModsDir},
		WorkshopDirs: probe.Chosen.WorkshopDirs,
	})
	t.Logf("scanned %d mods, notes=%v", len(res.Mods), res.Notes)
	if len(res.Mods) < 6 {
		t.Fatalf("期望至少 6 个官方模块，实际 %d: %+v", len(res.Mods), res.Mods)
	}
	seen := map[string]bool{}
	for _, m := range res.Mods {
		seen[m.PackageID] = true
		if m.Unparseable {
			t.Errorf("官方模块不应无法解析: %+v", m)
		}
	}
	for _, id := range []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.ideology", "ludeon.rimworld.biotech", "ludeon.rimworld.anomaly", "ludeon.rimworld.odyssey"} {
		if !seen[id] {
			t.Errorf("缺少官方模块 %s", id)
		}
	}
	for _, m := range res.Mods {
		if m.PackageID == "ludeon.rimworld.royalty" {
			if len(m.ForceLoadBefore) == 0 || m.Author != "Ludeon Studios" {
				t.Errorf("royalty parsed wrong: %+v", m)
			}
			if m.Name != "Royalty" {
				t.Errorf("royalty name from ExpansionDefs = %q", m.Name)
			}
		}
	}
}

func TestScanOfficialMissingAboutFallsBackToExpansionDefs(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	makeGameDir(t, game)
	// 官方模块目录存在但没有任何 About 文件
	if err := os.MkdirAll(filepath.Join(game, "Data", "Royalty", "Defs"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(game, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"), `<Defs>
  <ExpansionDef><label>Royalty</label><description>Royalty desc</description><linkedMod>Ludeon.RimWorld.Royalty</linkedMod></ExpansionDef>
</Defs>`)
	res := Scan(ScanInput{GameDirs: []string{game}})
	if len(res.Mods) != 1 {
		t.Fatalf("mods = %+v", res.Mods)
	}
	m := res.Mods[0]
	if m.PackageID != "ludeon.rimworld.royalty" || m.Name != "Royalty" || m.Description != "Royalty desc" || m.Source != SourceLudeon || m.Unparseable {
		t.Errorf("fallback = %+v", m)
	}
	// 非官方目录缺失 About 不应因 ExpansionDefs 被误判
	local := filepath.Join(game, "Mods", "EmptyOfficialLike")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	res = Scan(ScanInput{GameDirs: []string{game}, LocalModDirs: []string{filepath.Join(game, "Mods")}})
	if len(res.Mods) != 1 {
		t.Errorf("local empty dir should not be scanned: %+v", res.Mods)
	}
}
