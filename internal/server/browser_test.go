package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"rimgo/internal/store"
)

// TestBrowserSmoke 是显式启用的浏览器验收；普通 Go 测试不需要 Node 或 Playwright。
func TestBrowserSmoke(t *testing.T) {
	if os.Getenv("RIMGO_BROWSER_TEST") != "1" {
		t.Skip("设置 RIMGO_BROWSER_TEST=1 运行浏览器验收")
	}
	f := newFixture(t)
	writeFile(t, filepath.Join(f.modsDir, "Catalog", "About", "About.xml"), `<ModMetaData><packageId>ui.catalog</packageId><name>Catalog Mod</name><author>Catalog Author</author><description>离线详情与草稿操作夹具</description><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	processState := filepath.Join(f.root, "process-state")
	writeFile(t, processState, "stopped")
	s := newTestServer(t, f)
	s.Process = &store.ProcessDetector{ListProcesses: func() ([]store.ProcessInfo, error) {
		state, err := os.ReadFile(processState)
		if err != nil || string(state) == "uncertain" {
			return nil, os.ErrPermission
		}
		if string(state) == "running" {
			return store.ListProcessNames("RimWorld")()
		}
		return nil, nil
	}}
	c := newClient(t, s)
	customWorkshop := filepath.Join(f.root, "custom workshop")
	writeFile(t, filepath.Join(customWorkshop, "200", "About", "About.xml"), `<ModMetaData><packageId>custom.workshop</packageId><name>Custom Workshop</name><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	fixtureJSON, err := json.Marshal(map[string]string{
		"url":            c.ts.URL,
		"workshopDir":    f.wsDir,
		"customWorkshop": customWorkshop,
		"modsConfig":     filepath.Join(f.userData, "Config", "ModsConfig.xml"),
		"dataDir":        f.dataDir,
		"processState":   processState,
		"coreDir":        filepath.Join(f.gameDir, "Data", "Core"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "scripts", "check-browser.mjs"))
	cmd.Env = append(os.Environ(), "RIMGO_BROWSER_FIXTURE="+string(fixtureJSON))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("浏览器验收失败: %v\n%s", err, out)
	}
	t.Log(string(out))
}
