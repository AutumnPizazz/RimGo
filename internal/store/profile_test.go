package store

import (
	"os"
	"strings"
	"testing"
)

func TestProfileCRUDAndExportImport(t *testing.T) {
	app := AppPaths{DataDir: t.TempDir()}
	p := &Profile{
		Name:            "默认方案",
		Version:         "1.7.5000 rev1275",
		ActiveMods:      []string{"ludeon.rimworld", "brrainz.harmony"},
		KnownExpansions: []string{"ludeon.rimworld.royalty"},
	}
	if err := SaveProfile(app, p); err != nil {
		t.Fatal(err)
	}
	if p.ID == "" || p.CreatedAt.IsZero() {
		t.Fatalf("profile fields not filled: %+v", p)
	}
	list, err := ListProfiles(app)
	if err != nil || len(list) != 1 || list[0].Name != "默认方案" || list[0].Count != 2 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	// 重命名
	if _, err := RenameProfile(app, p.ID, "新名字"); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProfile(app, p.ID)
	if err != nil || loaded.Name != "新名字" {
		t.Fatalf("loaded = %+v err=%v", loaded, err)
	}
	// 复制
	cp, err := DuplicateProfile(app, p.ID, "")
	if err != nil || cp.ID == p.ID || !strings.Contains(cp.Name, "副本") || len(cp.ActiveMods) != 2 {
		t.Fatalf("copy = %+v err=%v", cp, err)
	}
	// 导出 RimSort JSON
	exported, err := ExportProfileJSON(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), `"activeMods"`) || !strings.Contains(string(exported), `"knownExpansions"`) || !strings.Contains(string(exported), `"version"`) {
		t.Errorf("export = %s", exported)
	}
	res, err := ImportProfileData("profile.json", exported)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "rimsort_json" || len(res.ActiveMods) != 2 || res.GameVersion != "1.7.5000 rev1275" || len(res.KnownExpansions) != 1 {
		t.Errorf("import = %+v", res)
	}
	// 删除
	if err := DeleteProfile(app, p.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = ListProfiles(app)
	if len(list) != 1 || list[0].ID != cp.ID {
		t.Errorf("after delete = %+v", list)
	}
	if _, err := LoadProfile(app, "../evil"); err == nil {
		t.Error("traversal should fail")
	}
}

func TestImportXMLFormats(t *testing.T) {
	modsConfig := `<?xml version="1.0" encoding="UTF-8"?>
<ModsConfigData>
  <version>1.7.5000 rev1275</version>
  <activeMods><li>a.one</li><li>b.two</li></activeMods>
  <knownExpansions><li>ludeon.rimworld.royalty</li></knownExpansions>
</ModsConfigData>`
	res, err := ImportProfileData("ModsConfig.xml", []byte(modsConfig))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "mods_config_xml" || res.GameVersion != "1.7.5000 rev1275" || strings.Join(res.ActiveMods, ",") != "a.one,b.two" || len(res.KnownExpansions) != 1 {
		t.Errorf("modsconfig import = %+v", res)
	}

	rml := `<ModList version="1.7"><modIds><li>x.y</li></modIds></ModList>`
	res, err = ImportProfileData("list.rml", []byte(rml))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "rml" || strings.Join(res.ActiveMods, ",") != "x.y" {
		t.Errorf("rml import = %+v", res)
	}

	rws := `<?xml version="1.0"?>
<savegame>
  <meta><version>1.7.1</version></meta>
  <modIds>
    <li>ludeon.rimworld</li>
    <li>some.mod</li>
  </modIds>
</savegame>`
	res, err = ImportProfileData("autosave.rws", []byte(rws))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "rws" || strings.Join(res.ActiveMods, ",") != "ludeon.rimworld,some.mod" || res.GameVersion != "1.7.1" {
		t.Errorf("rws import = %+v", res)
	}

	// 错误格式
	if _, err := ImportProfileData("bad.json", []byte(`{"activeMods":[]}`)); err == nil {
		t.Error("missing version should fail")
	}
	if _, err := ImportProfileData("bad.txt", []byte("plain")); err == nil {
		t.Error("unknown format should fail")
	}
	if _, err := ImportProfileData("bad.xml", []byte(`<Other><x/></Other>`)); err == nil {
		t.Error("xml without mod list should fail")
	}
}

func TestImportRealFiles(t *testing.T) {
	// 开发机真实 ModsConfig.xml 可作为导入样本
	path := os.Getenv("RIMGO_TEST_MODSCONFIG")
	if path == "" {
		path = os.Getenv("HOME") + "/.config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios/Config/ModsConfig.xml"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("未找到真实 ModsConfig.xml")
	}
	res, err := ImportProfileData("ModsConfig.xml", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ActiveMods) == 0 || res.GameVersion == "" {
		t.Errorf("real import = %+v", res)
	}
}
