package rimworld

import (
	"os"
	"strings"
	"testing"
)

const sampleModsConfig = `<?xml version='1.0' encoding='UTF-8'?>
<ModsConfigData>
  <version>1.7.5000 rev1275</version>
  <activeMods>
    <li>brrainz.harmony</li>
    <li>Ludeon.RimWorld</li>
  </activeMods>
  <knownExpansions>
    <li>ludeon.rimworld.royalty</li>
    <li>ludeon.rimworld.ideology</li>
  </knownExpansions>
  <unknownSetting foo="bar">keep me</unknownSetting>
</ModsConfigData>`

func TestParseModsConfigAndRender(t *testing.T) {
	mc, err := ParseModsConfig([]byte(sampleModsConfig))
	if err != nil {
		t.Fatal(err)
	}
	if mc.Version != "1.7.5000 rev1275" || len(mc.ActiveMods) != 2 || mc.ActiveMods[1] != "Ludeon.RimWorld" {
		t.Fatalf("parsed = %+v", mc)
	}
	if len(mc.KnownExpansions) != 2 {
		t.Fatalf("known = %v", mc.KnownExpansions)
	}
	out := string(mc.RenderActive([]string{"ludeon.rimworld", "New.Mod", "brrainz.harmony"}))
	if !strings.Contains(out, `<li>Ludeon.RimWorld</li>`) {
		t.Errorf("original case not preserved: %s", out)
	}
	if !strings.Contains(out, `<li>New.Mod</li>`) {
		t.Errorf("new mod missing: %s", out)
	}
	// 顺序：新 activeMods 顺序
	idx1 := strings.Index(out, "<li>Ludeon.RimWorld</li>")
	idx2 := strings.Index(out, "New.Mod")
	if idx1 < 0 || idx2 < 0 || idx1 > idx2 {
		t.Errorf("order wrong: %s", out)
	}
	if !strings.Contains(out, "1.7.5000 rev1275") || !strings.Contains(out, "ludeon.rimworld.royalty") {
		t.Errorf("version/knownExpansions lost: %s", out)
	}
	if !strings.Contains(out, `<unknownSetting foo="bar">keep me</unknownSetting>`) {
		t.Errorf("unknown node lost: %s", out)
	}
	if idx := strings.Index(out, "udeon.rimworld.ideology"); idx >= 0 {
		// knownExpansions 保留
	} else {
		t.Errorf("knownExpansions mod missing")
	}
	// 重新解析写出的结果
	mc2, err := ParseModsConfig([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(mc2.ActiveMods, ","); got != "Ludeon.RimWorld,New.Mod,brrainz.harmony" {
		t.Errorf("roundtrip active = %q", got)
	}
	if mc2.Version != mc.Version || len(mc2.KnownExpansions) != 2 {
		t.Errorf("roundtrip lost metadata: %+v", mc2)
	}
	// 原始树未被修改
	if len(mc.ActiveMods) != 2 {
		t.Error("original ModsConfig mutated")
	}
}

func TestModsConfigInsertActiveMods(t *testing.T) {
	data := `<ModsConfigData><version>1.7</version><knownExpansions><li>a</li></knownExpansions></ModsConfigData>`
	mc, err := ParseModsConfig([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if mc.ActiveModsPresent {
		t.Error("ActiveModsPresent should be false")
	}
	out := string(mc.RenderActive([]string{"x.y"}))
	if !strings.Contains(out, "<activeMods>\n        <li>x.y</li>\n    </activeMods>") {
		t.Errorf("unexpected rendering:\n%s", out)
	}
	mc2, err := ParseModsConfig([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if !mc2.ActiveModsPresent || len(mc2.ActiveMods) != 1 {
		t.Errorf("reparse = %+v", mc2)
	}
}

func TestNewModsConfig(t *testing.T) {
	mc := NewModsConfig("1.7.5041 rev1065", []string{"ludeon.rimworld"}, []string{"ludeon.rimworld.royalty"})
	out := string(mc.RenderNew([]string{"ludeon.rimworld", "a.b"}, []string{"ludeon.rimworld.royalty", "ludeon.rimworld.ideology"}))
	if !strings.HasPrefix(out, DefaultHeader) {
		t.Errorf("header missing: %q", out[:50])
	}
	parsed, err := ParseModsConfig([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Version != "1.7.5041 rev1065" {
		t.Errorf("version = %q", parsed.Version)
	}
	if got := strings.Join(parsed.ActiveMods, ","); got != "ludeon.rimworld,a.b" {
		t.Errorf("active = %q", got)
	}
	if got := strings.Join(parsed.KnownExpansions, ","); got != "ludeon.rimworld.royalty,ludeon.rimworld.ideology" {
		t.Errorf("known = %q", got)
	}
}

func TestParseModsConfigErrors(t *testing.T) {
	if _, err := ParseModsConfig([]byte(`<Other/>`)); err == nil {
		t.Error("expected wrong root error")
	}
	if _, err := ParseModsConfig([]byte(`<ModsConfigData><activeMods>`)); err == nil {
		t.Error("expected malformed error")
	}
}

func TestReadRealModsConfig(t *testing.T) {
	path := os.Getenv("RIMGO_TEST_MODSCONFIG")
	if path == "" {
		t.Skip("未设置 RIMGO_TEST_MODSCONFIG")
	}
	mc, err := ReadModsConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if mc.Version == "" || len(mc.ActiveMods) == 0 {
		t.Fatalf("unexpected real config: version=%q active=%d", mc.Version, len(mc.ActiveMods))
	}
	rendered := string(mc.RenderActive(mc.ActiveMods))
	mc2, err := ParseModsConfig([]byte(rendered))
	if err != nil {
		t.Fatalf("rendered config reparse failed: %v", err)
	}
	if strings.Join(mc.ActiveMods, "\n") != strings.Join(mc2.ActiveMods, "\n") {
		t.Error("activeMods changed after roundtrip")
	}
	if strings.Join(mc.KnownExpansions, ",") != strings.Join(mc2.KnownExpansions, ",") {
		t.Error("knownExpansions changed after roundtrip")
	}
}
