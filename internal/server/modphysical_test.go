package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rimgo/internal/store"
)

func TestPhysicalDisableAPI(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	_, modsResp, _ := c.do("GET", "/api/mods", nil, nil)
	paths := map[string]string{}
	sources := map[string]string{}
	for _, raw := range modsResp["mods"].([]any) {
		m := raw.(map[string]any)
		id := m["packageId"].(string)
		paths[id] = m["path"].(string)
		sources[id] = m["source"].(string)
	}
	localPath := paths["test.dep"]
	workshopPath := paths["ws.mod"]
	corePath := paths["ludeon.rimworld"]
	if sources["test.dep"] != "LOCAL" || sources["ws.mod"] != "STEAM_WORKSHOP" || sources["ludeon.rimworld"] != "LUDEON" {
		t.Fatalf("unexpected fixture sources: %v", sources)
	}
	originalConfig, err := os.ReadFile(filepath.Join(f.userData, "Config", "ModsConfig.xml"))
	if err != nil {
		t.Fatal(err)
	}

	// 含未知路径的混合请求整体拒绝，不能先改本地文件。
	resp, data, _ := c.do("POST", "/api/mods/physical", map[string]any{"disabled": true, "paths": []string{localPath, filepath.Join(f.root, "outside")}}, nil)
	if resp.StatusCode != http.StatusBadRequest || data["code"] != "mod_not_found" {
		t.Fatalf("unknown path: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(localPath, "About", "About.xml")); err != nil {
		t.Fatalf("rejected request changed local mod: %v", err)
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": true, "paths": []string{}}, nil)
	if resp.StatusCode != http.StatusBadRequest || data["code"] != "invalid_request" {
		t.Fatalf("empty paths: %d %v", resp.StatusCode, data)
	}

	// 本地与工坊批量物理禁用。
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": true, "paths": []string{localPath, workshopPath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 2 || data["failed"].(float64) != 0 {
		t.Fatalf("disable batch: %d %v", resp.StatusCode, data)
	}
	for _, p := range []string{localPath, workshopPath} {
		if _, err := os.Stat(filepath.Join(p, "About", "About.xml.disabled")); err != nil {
			t.Fatalf("mod not disabled: %s %v", p, err)
		}
		if _, err := os.Stat(filepath.Join(p, "About", "About.xml")); !os.IsNotExist(err) {
			t.Fatalf("About.xml still exists: %s %v", p, err)
		}
	}
	// 物理禁用只改模组文件，不改写 ModsConfig.xml。
	gotConfig, _ := os.ReadFile(filepath.Join(f.userData, "Config", "ModsConfig.xml"))
	if string(gotConfig) != string(originalConfig) {
		t.Fatalf("physical disable must not rewrite ModsConfig.xml")
	}
	// 接口已刷新扫描结果。
	_, modsResp, _ = c.do("GET", "/api/mods", nil, nil)
	disabledState := map[string]bool{}
	for _, raw := range modsResp["mods"].([]any) {
		m := raw.(map[string]any)
		disabledState[m["packageId"].(string)] = m["disabled"] == true
	}
	if !disabledState["test.dep"] || !disabledState["ws.mod"] || disabledState["test.consumer"] {
		t.Fatalf("scan state after disable = %v", disabledState)
	}

	// 同时存在两个 About 文件时报告冲突，不覆盖其他模组；批量部分失败仍返回明细。
	if err := os.WriteFile(filepath.Join(localPath, "About", "About.xml"), []byte("<old/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{localPath, workshopPath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 || data["failed"].(float64) != 1 {
		t.Fatalf("partial enable: %d %v", resp.StatusCode, data)
	}
	results := data["results"].([]any)
	var conflictErr string
	for _, raw := range results {
		r := raw.(map[string]any)
		if r["path"] == localPath && r["ok"] == false {
			conflictErr, _ = r["error"].(string)
		}
	}
	if !strings.Contains(conflictErr, "同时存在") {
		t.Fatalf("conflict error = %q, results = %v", conflictErr, results)
	}
	if _, err := os.Stat(filepath.Join(workshopPath, "About", "About.xml")); err != nil {
		t.Fatalf("workshop mod not re-enabled: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localPath, "About", "About.xml.disabled")); err != nil {
		t.Fatalf("conflict should keep .disabled: %v", err)
	}
	// 清理冲突文件后可以正常解除。
	if err := os.Remove(filepath.Join(localPath, "About", "About.xml")); err != nil {
		t.Fatal(err)
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{localPath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 {
		t.Fatalf("enable after conflict: %d %v", resp.StatusCode, data)
	}

	// 游戏运行中拒绝，不改文件。
	if err := os.WriteFile(filepath.Join(localPath, "About", "About.xml.disabled"), []byte("<x/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(localPath, "About", "About.xml")); err != nil {
		t.Fatal(err)
	}
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("RimWorld")}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{localPath}}, nil)
	if resp.StatusCode != http.StatusConflict || data["code"] != "game_running" {
		t.Fatalf("running guard: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(localPath, "About", "About.xml.disabled")); err != nil {
		t.Fatalf("running guard changed file: %v", err)
	}

	// 进程无法确认时需要确认；取消不修改，确认后执行。
	s.Process = &store.ProcessDetector{ListProcesses: func() ([]store.ProcessInfo, error) { return nil, os.ErrPermission }}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{localPath}}, nil)
	if resp.StatusCode != http.StatusConflict || data["code"] != "need_confirm" || data["reason"] != "process_uncertain" {
		t.Fatalf("uncertain guard: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(localPath, "About", "About.xml.disabled")); err != nil {
		t.Fatalf("uncertain cancel changed file: %v", err)
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{localPath}, "confirmProcessUncertain": true}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 {
		t.Fatalf("uncertain confirm: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(localPath, "About", "About.xml")); err != nil {
		t.Fatalf("confirmed enable failed: %v", err)
	}

	// 官方模块同样允许解除和物理禁用；禁用后仍可再解除恢复。
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("bash")}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{corePath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 {
		t.Fatalf("official enable: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(corePath, "About", "About.xml")); err != nil {
		t.Fatalf("official About.xml not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(corePath, "About", "About.xml.disabled")); !os.IsNotExist(err) {
		t.Fatalf("official About.xml.disabled still exists: %v", err)
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": true, "paths": []string{corePath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 {
		t.Fatalf("official disable: %d %v", resp.StatusCode, data)
	}
	if _, err := os.Stat(filepath.Join(corePath, "About", "About.xml.disabled")); err != nil {
		t.Fatalf("official About.xml.disabled not created: %v", err)
	}
	_, modsResp, _ = c.do("GET", "/api/mods", nil, nil)
	for _, raw := range modsResp["mods"].([]any) {
		m := raw.(map[string]any)
		if m["packageId"] == "ludeon.rimworld" && m["disabled"] != true {
			t.Fatalf("official disable state not refreshed: %v", m)
		}
	}
	resp, data, _ = c.do("POST", "/api/mods/physical", map[string]any{"disabled": false, "paths": []string{corePath}}, nil)
	if resp.StatusCode != http.StatusOK || data["success"].(float64) != 1 {
		t.Fatalf("official re-enable: %d %v", resp.StatusCode, data)
	}
}
