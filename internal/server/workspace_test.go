package server

import (
	"net/http"
	"path/filepath"
	"testing"
)

func TestModsPreferredCopies(t *testing.T) {
	f := newFixture(t)
	local := filepath.Join(f.modsDir, "DepMod")
	steam := filepath.Join(f.wsDir, "67890")
	writeFile(t, filepath.Join(steam, "About", "About.xml"), `<ModMetaData><packageId>test.dep</packageId><name>Steam Dep</name></ModMetaData>`)
	// 无法解析的同 ID 副本不能成为可加载副本。
	writeFile(t, filepath.Join(f.modsDir, "Broken", "About", "About.xml"), `<ModMetaData><packageId>test.dep</packageId>`)
	c := newClient(t, newTestServer(t, f))
	resp, data, _ := c.do("GET", "/api/mods", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mods status=%d", resp.StatusCode)
	}
	copies := data["preferredCopies"].(map[string]any)
	dep := copies["test.dep"].(map[string]any)
	if dep["bare"] != local || dep["steam"] != steam {
		t.Fatalf("副本路径未遵循领域层优先级: %v", dep)
	}
	core := copies["ludeon.rimworld"].(map[string]any)
	if core["bare"] != filepath.Join(f.gameDir, "Data", "Core") {
		t.Fatalf("官方副本错误: %v", core)
	}
}
