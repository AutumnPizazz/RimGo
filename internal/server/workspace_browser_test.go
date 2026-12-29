package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 大列表与布局验收不写游戏文件，和核心安全保存冒烟分开计时。
func TestBrowserWorkspace(t *testing.T) {
	if os.Getenv("RIMGO_BROWSER_TEST") != "1" {
		t.Skip("设置 RIMGO_BROWSER_TEST=1 运行浏览器验收")
	}
	f := newFixture(t)
	active := []string{"brrainz.harmony", "ludeon.rimworld", "ludeon.rimworld.royalty", "ui.duplicate_steam", "missing.example_steam"}
	for i := range 600 {
		id := fmt.Sprintf("ui.catalog.%03d", i)
		name := fmt.Sprintf("%03d 中文模组与长名称 %s", i, strings.Repeat("Long Mod Name ", 8))
		writeFile(t, filepath.Join(f.modsDir, fmt.Sprintf("中文 模组 %03d", i), "About", "About.xml"), `<ModMetaData><packageId>`+id+`</packageId><name>`+name+`</name><author>Catalog Author</author><description>`+strings.Repeat("离线描述与长内容。", 200)+`</description><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
		if i < 300 {
			active = append(active, id)
		}
	}
	writeFile(t, filepath.Join(f.modsDir, "Duplicate", "About", "About.xml"), `<ModMetaData><packageId>ui.duplicate</packageId><name>Local Duplicate</name><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	writeFile(t, filepath.Join(f.wsDir, "67890", "About", "About.xml"), `<ModMetaData><packageId>ui.duplicate</packageId><name>Workshop Duplicate</name><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	writeFile(t, filepath.Join(f.modsDir, "Broken", "About", "About.xml"), `<ModMetaData><packageId>ui.duplicate</packageId>`)
	configPath := filepath.Join(f.userData, "Config", "ModsConfig.xml")
	writeFile(t, configPath, `<ModsConfigData><version>1.7</version><activeMods><li>`+strings.Join(active, "</li><li>")+`</li></activeMods><knownExpansions><li>ludeon.rimworld.royalty</li></knownExpansions></ModsConfigData>`)
	c := newClient(t, newTestServer(t, f))
	fixtureJSON, err := json.Marshal(map[string]any{"url": c.ts.URL, "modsConfig": configPath, "activeCount": len(active)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "scripts", "check-workspace.mjs"))
	cmd.Env = append(os.Environ(), "RIMGO_BROWSER_FIXTURE="+string(fixtureJSON))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("工作台浏览器验收失败: %v\n%s", err, out)
	}
	t.Log(string(out))
}
