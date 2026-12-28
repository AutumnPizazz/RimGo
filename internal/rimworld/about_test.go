package rimworld

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAboutBasicAndVersionBlocks(t *testing.T) {
	xmlData := "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"utf-8\"?>\n" + `<ModMetaData>
  <packageId>Some.Mod</packageId>
  <name>测试模组</name>
  <author>Alice</author>
  <description>hello</description>
  <supportedVersions><li>1.7</li></supportedVersions>
  <loadAfter><li>BASE.A</li></loadAfter>
  <loadBefore><li>BASE.B</li></loadBefore>
  <forceLoadAfter><li>Force.C</li></forceLoadAfter>
  <incompatibleWith><li>Old.Enemy</li></incompatibleWith>
  <loadAfterByVersion>
    <v1.6><li>Old.Only</li></v1.6>
    <v1.7><li>New.Dep</li></v1.7>
  </loadAfterByVersion>
  <loadBeforeByVersion>
    <v1.7></v1.7>
  </loadBeforeByVersion>
  <incompatibleWithByVersion>
    <v1.7><li>New.Enemy</li></v1.7>
  </incompatibleWithByVersion>
  <modDependencies>
    <li><packageId>Base.Dep</packageId><displayName>Base</displayName>
      <alternativePackageIds><li>Alt.Dep</li></alternativePackageIds>
    </li>
  </modDependencies>
  <modDependenciesByVersion>
    <v1.7>
      <li><packageId>Only17.Dep</packageId></li>
    </v1.7>
  </modDependenciesByVersion>
</ModMetaData>`
	a, err := ParseAbout([]byte(xmlData))
	if err != nil {
		t.Fatalf("ParseAbout: %v", err)
	}
	if a.PackageID != "some.mod" || a.RawPackageID != "Some.Mod" || a.LegacyID {
		t.Fatalf("package id = %+v", a)
	}
	if a.Name != "测试模组" || a.Author != "Alice" || a.Description != "hello" {
		t.Fatalf("basic fields = %+v", a)
	}
	if got := strings.Join(a.LoadAfter, ","); got != "new.dep" {
		t.Errorf("loadAfter = %q", got)
	}
	if len(a.LoadBefore) != 0 {
		t.Errorf("loadBefore should be cleared by empty v1.7 block: %v", a.LoadBefore)
	}
	if got := strings.Join(a.IncompatibleWith, ","); got != "new.enemy" {
		t.Errorf("incompatibleWith = %q", got)
	}
	if got := strings.Join(a.ForceLoadAfter, ","); got != "force.c" {
		t.Errorf("forceLoadAfter = %q", got)
	}
	if len(a.Dependencies) != 1 || a.Dependencies[0].PackageID != "only17.dep" {
		t.Errorf("deps should be replaced by v1.7: %+v", a.Dependencies)
	}
	if !a.HasSupportedVersions || len(a.SupportedVersions) != 1 {
		t.Errorf("supportedVersions = %+v", a)
	}
}

func TestParseAboutNoVersionBlockKeepsBase(t *testing.T) {
	data := `<ModMetaData><packageId>a.b</packageId>
<loadAfter><li>x</li></loadAfter>
<loadAfterByVersion><v1.6><li>y</li></v1.6></loadAfterByVersion>
<modDependencies><li><packageId>d1</packageId>
<alternativePackageIds><li>alt1</li><li>alt2</li></alternativePackageIds></li></modDependencies>
</ModMetaData>`
	a, err := ParseAbout([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(a.LoadAfter, ","); got != "x" {
		t.Errorf("loadAfter = %q", got)
	}
	if len(a.Dependencies) != 1 || len(a.Dependencies[0].AlternativeIDs) != 2 || a.Dependencies[0].AlternativeIDs[0] != "alt1" {
		t.Errorf("deps = %+v", a.Dependencies)
	}
	if a.HasSupportedVersions {
		t.Error("supportedVersions should be absent")
	}
}

func TestParseAboutLegacyID(t *testing.T) {
	caseXML := `<?xml version="1.0"?>
<ModMetaData>
  <author>Ludeon Studios</author>
  <name>Test Mod!</name>
  <description>Some description text</description>
</ModMetaData>`
	a, err := ParseAbout([]byte(caseXML))
	if err != nil {
		t.Fatalf("ParseAbout: %v", err)
	}
	if !a.LegacyID {
		t.Fatalf("expected legacy id, got %q", a.PackageID)
	}
	// 期望值按 RimWorld 算法独立计算：author+"hash" 与 name 的非字母数字替换。
	if strings.ContainsAny(a.PackageID, " ") || strings.Contains(a.PackageID, "!") {
		t.Errorf("legacy id contains raw invalid chars: %q", a.PackageID)
	}
	if a.PackageID != "ludeonhstudios371.testhmodi" {
		t.Errorf("legacy id = %q, want ludeonhstudios371.testhmodi", a.PackageID)
	}
	if id, ok := LegacyPackageID("作者", "模组", nil); !ok || id != "QX189.TC" {
		t.Errorf("unicode legacy id = %q ok=%v", id, ok)
	}
	// 缺少 name/author 无法生成
	if _, err := ParseAbout([]byte(`<ModMetaData><name>x</name></ModMetaData>`)); err == nil {
		t.Error("expected error for missing author with no packageId")
	}
}

func TestParseAboutMissingDescriptionUsesDefault(t *testing.T) {
	withDesc := `<ModMetaData><packageId></packageId><author>Bob</author><name>N</name></ModMetaData>`
	a, err := ParseAbout([]byte(withDesc))
	if err != nil {
		t.Fatal(err)
	}
	// 缺 description 与显式 "No description provided." 应得到相同 ID
	explicit := `<ModMetaData><packageId></packageId><author>Bob</author><name>N</name><description>No description provided.</description></ModMetaData>`
	b, err := ParseAbout([]byte(explicit))
	if err != nil {
		t.Fatal(err)
	}
	if a.PackageID != b.PackageID {
		t.Errorf("default description mismatch: %q vs %q", a.PackageID, b.PackageID)
	}
	// 空 description 与缺失不同
	empty := `<ModMetaData><packageId></packageId><author>Bob</author><name>N</name><description></description></ModMetaData>`
	c, err := ParseAbout([]byte(empty))
	if err != nil {
		t.Fatal(err)
	}
	if c.PackageID == a.PackageID {
		t.Errorf("empty description should differ from missing description: %q", c.PackageID)
	}
}

func TestParseAboutMalformed(t *testing.T) {
	if _, err := ParseAbout([]byte(`<ModMetaData><packageId>x</ModMetaData>`)); err == nil {
		t.Error("expected malformed XML error")
	}
	if _, err := ParseAbout([]byte(`<NotMod/>`)); err == nil {
		t.Error("expected wrong root error")
	}
}

func TestParseAboutFileUsesDisabled(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "About.xml.disabled")
	content := "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ModMetaData><packageId>X.Y</packageId><name>N</name></ModMetaData>"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := ParseAboutFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if a.PackageID != "x.y" {
		t.Errorf("package = %q", a.PackageID)
	}
}

func TestParseOfficialDisabledAboutFiles(t *testing.T) {
	gameDir := "/mnt/SSD-C/SteamLibrary/steamapps/common/RimWorld"
	if _, err := os.Stat(gameDir); err != nil {
		t.Skip("开发机游戏目录不存在")
	}
	dirs, _ := filepath.Glob(filepath.Join(gameDir, "Data", "*", "About", "About.xml.disabled"))
	if len(dirs) == 0 {
		t.Skip("没有官方 About.xml.disabled")
	}
	for _, p := range dirs {
		a, err := ParseAboutFile(p)
		if err != nil {
			t.Fatalf("ParseAboutFile(%s): %v", p, err)
		}
		if a.PackageID == "" {
			t.Errorf("%s: empty packageId", p)
		}
	}
}

func TestLoadFolders(t *testing.T) {
	data := `<?xml version="1.0" encoding="UTF-8"?>
<loadFolders>
  <v1.6><li>/</li><li>1.6</li></v1.6>
  <v1.7><li>/</li><li IfModActive="foo.bar">1.7</li></v1.7>
</loadFolders>`
	lf, err := ParseLoadFolders([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if !lf.Has17Content() || !lf.Has17Block() {
		t.Errorf("expected 1.7 content")
	}
	if got := lf.Blocks[1].Entries[0].Path; got != "" {
		t.Errorf("root path = %q", got)
	}
	if got := lf.Blocks[1].Entries[1].Path; got != "1.7" {
		t.Errorf("version dir = %q", got)
	}
	empty := `<?xml version="1.0"?><loadFolders><v1.7></v1.7></loadFolders>`
	lf2, err := ParseLoadFolders([]byte(empty))
	if err != nil {
		t.Fatal(err)
	}
	if lf2.Has17Content() || !lf2.Has17Block() {
		t.Errorf("empty 1.7 block should have block but not content")
	}
	if !((*LoadFolders)(nil)).Has17Content() {
		t.Error("nil loadfolders means no restriction")
	}
}
