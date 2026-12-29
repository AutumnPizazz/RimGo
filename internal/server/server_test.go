package server

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"rimgo/internal/rimworld"
	"rimgo/internal/scan"
	"rimgo/internal/store"
)

// 夹具：临时目录里构造 Steam 库、游戏目录、用户数据目录与 ModsConfig.xml。
type fixture struct {
	root     string
	home     string
	dataDir  string
	gameDir  string
	userData string
	modsDir  string
	wsDir    string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	lib := filepath.Join(home, ".local", "share", "Steam")
	game := filepath.Join(lib, "steamapps", "common", "RimWorld")
	writeFile(t, filepath.Join(lib, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+lib+`" }
}`)
	writeFile(t, filepath.Join(game, "Version.txt"), "1.7.5041 rev1065\n")
	writeFile(t, filepath.Join(game, "Data", "Core", "About", "About.xml.disabled"), `<ModMetaData><packageId>Ludeon.RimWorld</packageId><author>Ludeon Studios</author></ModMetaData>`)
	writeFile(t, filepath.Join(game, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"), `<Defs><ExpansionDef><label>Core</label><description>Core desc</description><linkedMod>Ludeon.RimWorld</linkedMod></ExpansionDef><ExpansionDef><label>Royalty</label><description>Royalty desc</description><linkedMod>Ludeon.RimWorld.Royalty</linkedMod></ExpansionDef></Defs>`)
	writeFile(t, filepath.Join(game, "Data", "Royalty", "About", "About.xml.disabled"), `<ModMetaData><packageId>Ludeon.RimWorld.Royalty</packageId><author>Ludeon Studios</author></ModMetaData>`)
	mods := filepath.Join(game, "Mods")
	writeFile(t, filepath.Join(mods, "Harmony", "About", "About.xml"), `<ModMetaData><packageId>brrainz.harmony</packageId><name>Harmony</name><author>Brrainz</author><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	writeFile(t, filepath.Join(mods, "DepMod", "About", "About.xml"), `<ModMetaData><packageId>test.dep</packageId><name>Dep Mod</name><author>A</author><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	writeFile(t, filepath.Join(mods, "Consumer", "About", "About.xml"), `<ModMetaData><packageId>test.consumer</packageId><name>Consumer</name><author>B</author><supportedVersions><li>1.7</li></supportedVersions><modDependencies><li><packageId>test.dep</packageId></li></modDependencies><loadAfter><li>brrainz.harmony</li></loadAfter></ModMetaData>`)
	// 工坊目录
	wsRoot := filepath.Join(lib, "steamapps", "workshop", "content", "294100")
	writeFile(t, filepath.Join(wsRoot, "12345", "About", "About.xml"), `<ModMetaData><packageId>ws.mod</packageId><name>Workshop Mod</name><author>W</author><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	userData := filepath.Join(home, ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios")
	writeFile(t, filepath.Join(userData, "Config", "ModsConfig.xml"), `<?xml version='1.0' encoding='UTF-8'?>
<ModsConfigData>
  <version>1.7.5000 rev1275</version>
  <activeMods>
    <li>brrainz.harmony</li>
    <li>ludeon.rimworld</li>
    <li>ludeon.rimworld.royalty</li>
    <li>test.consumer</li>
    <li>test.dep</li>
  </activeMods>
  <knownExpansions>
    <li>ludeon.rimworld.royalty</li>
  </knownExpansions>
</ModsConfigData>`)
	return &fixture{root: root, home: home, dataDir: filepath.Join(root, "appdata"), gameDir: game, userData: userData, modsDir: mods, wsDir: wsRoot}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) env() *scan.Env {
	return &scan.Env{Platform: scan.PlatformLinux, Home: f.home, Getenv: func(string) string { return "" }}
}

func newTestServer(t *testing.T, f *fixture) *Server {
	t.Helper()
	s, err := New(Options{DataDir: f.dataDir, Env: f.env(), Port: 0,
		Process: &store.ProcessDetector{ListProcesses: store.ListProcessNames("bash")}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type testClient struct {
	t     *testing.T
	ts    *httptest.Server
	token string
}

func newClient(t *testing.T, s *Server) *testClient {
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	// 记录实际测试端口
	hostport := strings.TrimPrefix(ts.URL, "http://")
	_, port, _ := net.SplitHostPort(hostport)
	p, _ := strconv.Atoi(port)
	s.SetPort(p)
	return &testClient{t: t, ts: ts, token: s.Token()}
}

func (c *testClient) do(method, path string, body any, mod func(*http.Request)) (*http.Response, map[string]any, string) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			reader = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			reader = strings.NewReader(string(b))
		}
	}
	req, err := http.NewRequest(method, c.ts.URL+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", c.ts.URL)
		req.Header.Set("X-Token", c.token)
	}
	if mod != nil {
		mod(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return resp, data, string(raw)
}

func TestSecurityChecks(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	// 不允许的 Host
	resp, data, _ := c.do("GET", "/api/state", nil, func(r *http.Request) { r.Host = "evil.example" })
	if resp.StatusCode != 403 || data["code"] != "invalid_host" {
		t.Errorf("bad host: %d %v", resp.StatusCode, data)
	}
	// 合法 Host
	resp, _, _ = c.do("GET", "/api/state", nil, nil)
	if resp.StatusCode != 200 {
		t.Errorf("state status = %d", resp.StatusCode)
	}
	// 写请求缺少 token
	resp, data, _ = c.do("POST", "/api/save", map[string]any{}, func(r *http.Request) { r.Header.Del("X-Token") })
	if resp.StatusCode != 403 || data["code"] != "invalid_token" {
		t.Errorf("no token: %d %v", resp.StatusCode, data)
	}
	// 写请求来源不同
	resp, data, _ = c.do("POST", "/api/save", map[string]any{}, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") })
	if resp.StatusCode != 403 || data["code"] != "invalid_origin" {
		t.Errorf("bad origin: %d %v", resp.StatusCode, data)
	}
	// Content-Type 不对
	resp, data, _ = c.do("POST", "/api/save", map[string]any{}, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if resp.StatusCode != 415 || data["code"] != "invalid_content_type" {
		t.Errorf("bad content type: %d %v", resp.StatusCode, data)
	}
	// 缺少 Origin 与 Referer
	resp, _, _ = c.do("POST", "/api/save", map[string]any{}, func(r *http.Request) { r.Header.Del("Origin") })
	if resp.StatusCode != 403 {
		t.Errorf("no origin status = %d", resp.StatusCode)
	}
	// Referer 允许
	resp, _, _ = c.do("PUT", "/api/rules/user", map[string]any{}, func(r *http.Request) {
		r.Header.Del("Origin")
		r.Header.Set("Referer", c.ts.URL+"/")
	})
	if resp.StatusCode != 200 {
		t.Errorf("referer request status = %d", resp.StatusCode)
	}
}

func TestStateAndMods(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	_, state, _ := c.do("GET", "/api/state", nil, nil)
	paths := state["paths"].(map[string]any)
	if paths["gameDir"] != f.gameDir || paths["userDataDir"] != f.userData {
		t.Errorf("paths = %v", paths)
	}
	if state["gameVersion"] != "1.7.5041 rev1065" {
		t.Errorf("gameVersion = %v", state["gameVersion"])
	}
	active := state["activeMods"].([]any)
	if len(active) != 5 {
		t.Errorf("active = %v", active)
	}
	_, modsResp, _ := c.do("GET", "/api/mods", nil, nil)
	mods := modsResp["mods"].([]any)
	if len(mods) != 6 { // Core, Royalty + 3 local + 1 workshop
		t.Errorf("mods count = %d", len(mods))
	}
	// 模组列表带生效规则字段
	for _, raw := range mods {
		m := raw.(map[string]any)
		if m["packageId"] == "test.consumer" {
			rules, ok := m["rules"].(map[string]any)
			if !ok || len(rules["order"].([]any)) == 0 {
				t.Errorf("consumer rules missing: %v", m["rules"])
			}
		}
	}
	// 诊断应报告 loadAfter 违反（consumer 加载在 harmony 后？实际 harmony 在前，consumer 在 harmony 后 —— 不违反）
	// 依赖：consumer 依赖 dep，当前 consumer 在 dep 前，应报错
	_, diagResp, _ := c.do("GET", "/api/diagnostics", nil, nil)
	diags := diagResp["diagnostics"].([]any)
	foundViolation := false
	for _, d := range diags {
		dd := d.(map[string]any)
		if dd["code"] == "load_order_violation" && dd["severity"] == "error" {
			foundViolation = true
			if dd["suggestion"] == "" {
				t.Errorf("violation missing suggestion: %v", dd)
			}
		}
	}
	if !foundViolation {
		t.Errorf("expected dependency violation: %v", diags)
	}
}

func TestSortAndSaveFlow(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	_, sortResp, _ := c.do("POST", "/api/sort", map[string]any{}, nil)
	after := toStrings(sortResp["after"])
	if len(after) != 5 {
		t.Fatalf("after = %v", after)
	}
	// harmony 与 core 在最前，core 在 royalty 前；dep 在 consumer 前
	if after[0] != "brrainz.harmony" || after[1] != "ludeon.rimworld" || after[2] != "ludeon.rimworld.royalty" {
		t.Errorf("after = %v", after)
	}
	if indexOf(after, "test.dep") > indexOf(after, "test.consumer") {
		t.Errorf("dependency not fulfilled: %v", after)
	}

	// 保存：游戏运行中拒绝
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("RimWorld")}
	resp, data, _ := c.do("POST", "/api/save", map[string]any{"activeMods": after}, nil)
	if resp.StatusCode != 409 || data["code"] != "game_running" {
		t.Errorf("running save: %d %v", resp.StatusCode, data)
	}
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("bash")}
	resp, data, _ = c.do("POST", "/api/save", map[string]any{"activeMods": after}, nil)
	if resp.StatusCode != 200 || data["saved"] != true {
		t.Fatalf("save failed: %d %s", resp.StatusCode, data)
	}
	// 备份存在
	_, backupsResp, _ := c.do("GET", "/api/backups", nil, nil)
	backups := backupsResp["backups"].([]any)
	if len(backups) != 1 {
		t.Errorf("backups = %v", backups)
	}
	// 重新读取 state active 顺序为新顺序
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	if strings.Join(toStrings(state["activeMods"]), ",") != strings.Join(after, ",") {
		t.Errorf("active after save = %v", state["activeMods"])
	}
	// 诊断应无错误
	_, diagResp, _ := c.do("GET", "/api/diagnostics", nil, nil)
	for _, d := range diagResp["diagnostics"].([]any) {
		dd := d.(map[string]any)
		if dd["severity"] == "error" {
			t.Errorf("unexpected error diag after sort: %v", dd)
		}
	}
	// 恢复备份
	b0 := backups[0].(map[string]any)["name"].(string)
	resp, data, _ = c.do("POST", "/api/backups/"+b0+"/restore", map[string]any{}, nil)
	if resp.StatusCode != 200 || data["restored"] != true {
		t.Fatalf("restore failed: %d %v", resp.StatusCode, data)
	}
	_, state, _ = c.do("GET", "/api/state", nil, nil)
	if len(toStrings(state["activeMods"])) != 5 || toStrings(state["activeMods"])[3] != "test.consumer" {
		t.Errorf("restored active = %v", state["activeMods"])
	}
}

func TestProfilesAndImport(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	// 首次设置未确认前不允许保存方案
	resp0, data0, _ := c.do("POST", "/api/profiles", map[string]any{"name": "方案一"}, nil)
	if resp0.StatusCode != 409 || data0["code"] != "first_run_not_confirmed" {
		t.Fatalf("first run guard: %d %v", resp0.StatusCode, data0)
	}
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)

	resp, prof, _ := c.do("POST", "/api/profiles", map[string]any{"name": "方案一"}, nil)
	if resp.StatusCode != 200 || prof["id"] == "" {
		t.Fatalf("create profile: %d %v", resp.StatusCode, prof)
	}
	id := prof["id"].(string)
	_, list, _ := c.do("GET", "/api/profiles", nil, nil)
	if len(list["profiles"].([]any)) != 1 {
		t.Errorf("profiles = %v", list)
	}
	// 复制
	_, dup, _ := c.do("POST", "/api/profiles/"+id, map[string]any{"action": "duplicate"}, nil)
	if dup["id"] == id || dup["id"] == "" {
		t.Errorf("duplicate = %v", dup)
	}
	// 重命名
	_, renamed, _ := c.do("PUT", "/api/profiles/"+id, map[string]any{"name": "改名"}, nil)
	if renamed["name"] != "改名" {
		t.Errorf("renamed = %v", renamed)
	}
	// 应用（返回 activeMods）
	_, applied, _ := c.do("POST", "/api/profiles/"+id, map[string]any{"action": "apply"}, nil)
	if len(toStrings(applied["activeMods"])) != 5 {
		t.Errorf("applied = %v", applied)
	}
	// 导出
	req, _ := http.NewRequest("GET", c.ts.URL+"/api/profiles/"+id+"/export", nil)
	expResp, _ := http.DefaultClient.Do(req)
	body, _ := io.ReadAll(expResp.Body)
	expResp.Body.Close()
	if expResp.StatusCode != 200 || !strings.Contains(string(body), `"activeMods"`) {
		t.Errorf("export = %d %s", expResp.StatusCode, body)
	}
	// 导入 JSON
	_, imp, _ := c.do("POST", "/api/profiles/import", map[string]any{
		"filename": "p.json", "content": `{"version":"1.7","activeMods":["a.b","c.d"],"knownExpansions":[]}`, "name": "导入", "save": true,
	}, nil)
	if imp["profile"] == nil {
		t.Errorf("import = %v", imp)
	}
	// 导入 rws
	_, imp2, _ := c.do("POST", "/api/profiles/import", map[string]any{
		"filename": "save.rws", "content": `<savegame><modIds><li>x.y</li></modIds></savegame>`,
	}, nil)
	if imp2["result"].(map[string]any)["format"] != "rws" {
		t.Errorf("rws import = %v", imp2)
	}
	// 删除
	resp, _, _ = c.do("DELETE", "/api/profiles/"+id, nil, nil)
	if resp.StatusCode != 200 {
		t.Errorf("delete status = %d", resp.StatusCode)
	}
}

func TestUserRulesAndCommunityRules(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	// 添加用户规则：consumer 必须在 dep 之前（与依赖 dep -> consumer 形成环；依赖是强制边，
	// 权重更高，应保留依赖、放弃用户规则，并在 unresolved 中给出解释）
	resp, data, _ := c.do("PUT", "/api/rules/user", map[string]any{
		"rules": map[string]any{"test.consumer": map[string]any{"loadBefore": map[string]any{"test.dep": map[string]any{"comment": "手动"}}}},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("put rules: %d %v", resp.StatusCode, data)
	}
	raw, err := os.ReadFile(s.app.UserRulesFile())
	if err != nil || !strings.Contains(string(raw), `"test.consumer"`) {
		t.Errorf("user rules file = %s err=%v", raw, err)
	}
	_, sortResp, _ := c.do("POST", "/api/sort", map[string]any{}, nil)
	after := toStrings(sortResp["after"])
	// dep 仍应在 consumer 前（强制依赖保留）
	if indexOf(after, "test.dep") > indexOf(after, "test.consumer") {
		t.Errorf("force dependency should win: %v", after)
	}
	if unres, ok := sortResp["unresolved"].([]any); !ok || len(unres) == 0 {
		t.Errorf("expected unresolved cycle info: %v", sortResp)
	}
	// 同层的普通用户规则应生效：test.dep 必须在 test.consumer 之前已成立，改为规则让 dep 在 core 后（跨层忽略）
	// 使用双本地模组验证用户规则可影响层内顺序
	writeFile(t, filepath.Join(f.modsDir, "Zeta", "About", "About.xml"), `<ModMetaData><packageId>test.zeta</packageId><name>Zeta</name><author>Z</author><supportedVersions><li>1.7</li></supportedVersions></ModMetaData>`)
	c.do("POST", "/api/scan", map[string]any{}, nil)
	// 启用列表中加入 test.zeta
	cur := append(after, "test.zeta")
	c.do("POST", "/api/save", map[string]any{"activeMods": cur}, nil)
	c.do("PUT", "/api/rules/user", map[string]any{
		"rules": map[string]any{"test.zeta": map[string]any{"loadBefore": map[string]any{"test.consumer": map[string]any{"comment": "先于"}}}},
	}, nil)
	_, sortResp2, _ := c.do("POST", "/api/sort", map[string]any{}, nil)
	after2 := toStrings(sortResp2["after"])
	if indexOf(after2, "test.zeta") > indexOf(after2, "test.consumer") {
		t.Errorf("same-layer user rule not applied: %v", after2)
	}
	// 社区规则下载（注入 fetchURL）与缓存
	origFetch := fetchURL
	fetchURL = func(url string) ([]byte, error) {
		return []byte(`{"timestamp":1,"rules":{"test.dep":{"loadBefore":{"brrainz.harmony":{"comment":"社区"}}}}}`), nil
	}
	defer func() { fetchURL = origFetch }()
	resp, data, _ = c.do("POST", "/api/community-rules/update", map[string]any{}, nil)
	if resp.StatusCode != 200 || data["updated"] != true {
		t.Fatalf("community update: %d %v", resp.StatusCode, data)
	}
	// 开启社区规则
	c.do("PUT", "/api/community-rules", map[string]any{"enabled": true}, nil)
	_, info, _ := c.do("GET", "/api/community-rules", nil, nil)
	if info["cached"] != true || info["enabled"] != true {
		t.Errorf("community info = %v", info)
	}
	// 下载失败保留旧缓存
	fetchURL = func(url string) ([]byte, error) { return nil, os.ErrDeadlineExceeded }
	resp, _, _ = c.do("POST", "/api/community-rules/update", map[string]any{}, nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("failed update status = %d", resp.StatusCode)
	}
	if _, err := os.Stat(s.app.CommunityRulesFile()); err != nil {
		t.Errorf("cache lost after failed update: %v", err)
	}
}

func TestConfigUpdateAndProbe(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	// 手动修改游戏目录路径后扫描仍工作
	resp, _, _ := c.do("POST", "/api/config/update", map[string]any{
		"paths": map[string]any{"gameDir": f.gameDir},
	}, nil)
	if resp.StatusCode != 200 {
		t.Errorf("config update status = %d", resp.StatusCode)
	}
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	paths := state["paths"].(map[string]any)
	if paths["manual"].(map[string]any)["gameDir"] != true {
		t.Errorf("manual flag missing: %v", paths)
	}
	// 重新探测不覆盖手动路径
	resp, _, _ = c.do("POST", "/api/probe/refresh", map[string]any{}, nil)
	if resp.StatusCode != 200 {
		t.Errorf("probe status = %d", resp.StatusCode)
	}
	// 首页可访问且带 token
	req, _ := http.NewRequest("GET", c.ts.URL+"/", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != 200 || !strings.Contains(string(body), s.Token()) {
		t.Errorf("index page missing token, status=%d", resp2.StatusCode)
	}
	// 静态资源
	req, _ = http.NewRequest("GET", c.ts.URL+"/static/app.js", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp3, _ := http.DefaultClient.Do(req)
	if resp3.StatusCode != 200 {
		t.Errorf("static status = %d", resp3.StatusCode)
	}
}

func toStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		out = append(out, x.(string))
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func TestProfileCompare(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	// 建立两个方案：A = 当前顺序，B 增删调序
	_, pA, _ := c.do("POST", "/api/profiles", map[string]any{"name": "A", "activeMods": []string{"a.one", "b.two", "c.three"}}, nil)
	_, pB, _ := c.do("POST", "/api/profiles", map[string]any{"name": "B", "activeMods": []string{"c.three", "a.one", "d.four"}}, nil)
	aID, bID := pA["id"].(string), pB["id"].(string)
	resp, res, _ := c.do("GET", "/api/profiles/compare?a="+aID+"&b="+bID, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("compare status = %d %v", resp.StatusCode, res)
	}
	if res["identical"] != false {
		t.Errorf("identical = %v", res["identical"])
	}
	onlyA := res["onlyInA"].([]any)
	onlyB := res["onlyInB"].([]any)
	reordered := res["reordered"].([]any)
	if len(onlyA) != 1 || onlyA[0].(map[string]any)["packageId"] != "b.two" {
		t.Errorf("onlyInA = %v", onlyA)
	}
	if len(onlyB) != 1 || onlyB[0].(map[string]any)["packageId"] != "d.four" {
		t.Errorf("onlyInB = %v", onlyB)
	}
	if len(reordered) != 2 {
		t.Errorf("reordered = %v", reordered)
	}
	// 相同方案
	_, res2, _ := c.do("GET", "/api/profiles/compare?a="+aID+"&b="+aID, nil, nil)
	if res2["identical"] != true {
		t.Errorf("identical compare = %v", res2)
	}
	// 缺参数
	resp, data, _ := c.do("GET", "/api/profiles/compare?a="+aID, nil, nil)
	if resp.StatusCode != 400 || data["code"] != "missing_params" {
		t.Errorf("missing params: %d %v", resp.StatusCode, data)
	}
}

func TestSortPreservesSteamSuffixAndCase(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	// 保存一个带 _steam 后缀与大小写的启用列表
	resp, data, _ := c.do("POST", "/api/sort", map[string]any{
		"activeMods": []string{"Test.Dep", "Brrainz.Harmony_steam", "test.consumer"},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("sort: %d %v", resp.StatusCode, data)
	}
	after := toStrings(data["after"])
	// 排序保持输入原始写法（包括 _steam 后缀与大小写）；dep 在 consumer 前
	idxDep, idxConsumer := indexOf(after, "Test.Dep"), indexOf(after, "test.consumer")
	if idxDep < 0 || idxConsumer < 0 || idxDep > idxConsumer {
		t.Errorf("after = %v", after)
	}
	foundHarmony := false
	for _, id := range after {
		if id == "Brrainz.Harmony_steam" {
			foundHarmony = true
		}
	}
	if !foundHarmony {
		t.Errorf("_steam suffix should be preserved: %v", after)
	}
}

func TestUserRulesFragmentMergeAndRemove(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	// 分两次添加不同方向规则，应合并而不是互相覆盖
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "fragment": map[string]any{
		"loadAfter": map[string]any{"test.dep": map[string]any{"comment": "a"}},
	}}, nil)
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "fragment": map[string]any{
		"loadBefore": map[string]any{"brrainz.harmony": map[string]any{"comment": "b"}},
	}}, nil)
	_, resp, _ := c.do("GET", "/api/rules/user", nil, nil)
	rulesMap := resp["rules"].(map[string]any)
	consumer := rulesMap["test.consumer"].(map[string]any)
	if len(consumer["loadAfter"].(map[string]any)) != 1 || len(consumer["loadBefore"].(map[string]any)) != 1 {
		t.Fatalf("rules not merged: %v", consumer)
	}
	// 添加置顶，再删除方向规则
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "fragment": map[string]any{
		"loadTop": map[string]any{"value": true, "comment": "顶"},
	}}, nil)
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "removeRule": map[string]any{"field": "loadAfter", "target": "test.dep"}}, nil)
	_, resp2, _ := c.do("GET", "/api/rules/user", nil, nil)
	consumer = resp2["rules"].(map[string]any)["test.consumer"].(map[string]any)
	if len(consumer["loadAfter"].(map[string]any)) != 0 || len(consumer["loadBefore"].(map[string]any)) != 1 {
		t.Errorf("remove failed: %v", consumer)
	}
	if consumer["loadTop"].(map[string]any)["value"] != true {
		t.Errorf("loadTop lost: %v", consumer)
	}
	// 清除置顶并删除最后一条规则后，该模组应从文件中消失
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "clearPosition": "loadTop"}, nil)
	c.do("PUT", "/api/rules/user", map[string]any{"modId": "test.consumer", "removeRule": map[string]any{"field": "loadBefore", "target": "brrainz.harmony"}}, nil)
	_, resp3, _ := c.do("GET", "/api/rules/user", nil, nil)
	rulesMap = resp3["rules"].(map[string]any)
	if _, exists := rulesMap["test.consumer"]; exists {
		t.Errorf("empty rule should be deleted: %v", rulesMap)
	}
}

func TestConcurrentAPIRequests(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	done := make(chan struct{})
	errs := make(chan error, 8)
	for i := 0; i < 4; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 5; j++ {
				if resp, _, _ := c.do("GET", "/api/state", nil, nil); resp.StatusCode != 200 {
					errs <- errInvalidStatus{resp.StatusCode}
					return
				}
				if resp, _, _ := c.do("GET", "/api/mods", nil, nil); resp.StatusCode != 200 {
					errs <- errInvalidStatus{resp.StatusCode}
					return
				}
			}
		}()
	}
	go func() {
		defer func() { done <- struct{}{} }()
		for j := 0; j < 3; j++ {
			c.do("POST", "/api/sort", map[string]any{}, nil)
			c.do("POST", "/api/scan", map[string]any{}, nil)
		}
	}()
	for i := 0; i < 5; i++ {
		<-done
	}
	close(errs)
	for err := range errs {
		t.Errorf("concurrent request failed: %v", err)
	}
}

type errInvalidStatus struct{ code int }

func (e errInvalidStatus) Error() string { return "status " + strconv.Itoa(e.code) }

func TestManualPathsSurviveRestart(t *testing.T) {
	f := newFixture(t)
	s1 := newTestServer(t, f)
	c1 := newClient(t, s1)
	c1.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	// 用户手动改本地模组目录到一个自定义位置
	customMods := filepath.Join(f.root, "custom-mods")
	writeFile(t, filepath.Join(customMods, "CustomMod", "About", "About.xml"), `<ModMetaData><packageId>custom.mod</packageId><name>Custom</name></ModMetaData>`)
	resp, _, _ := c1.do("POST", "/api/config/update", map[string]any{"paths": map[string]any{"localModsDir": customMods}}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("update failed: %d", resp.StatusCode)
	}
	// 重启服务器（同一 dataDir）
	s2 := newTestServer(t, f)
	c2 := newClient(t, s2)
	_, modsResp, _ := c2.do("GET", "/api/mods", nil, nil)
	found := false
	for _, raw := range modsResp["mods"].([]any) {
		if raw.(map[string]any)["packageId"] == "custom.mod" {
			found = true
		}
	}
	if !found {
		t.Errorf("custom local mods dir not used after restart: %v", modsResp["mods"])
	}
	_, state2, _ := c2.do("GET", "/api/state", nil, nil)
	paths := state2["paths"].(map[string]any)
	if paths["localModsDir"] != customMods {
		t.Errorf("localModsDir = %v, want %s", paths["localModsDir"], customMods)
	}
	if paths["manual"].(map[string]any)["localModsDir"] != true {
		t.Errorf("manual flag lost: %v", paths["manual"])
	}
	// 重新探测不应覆盖手动路径
	c2.do("POST", "/api/probe/refresh", map[string]any{}, nil)
	_, state3, _ := c2.do("GET", "/api/state", nil, nil)
	if state3["paths"].(map[string]any)["localModsDir"] != customMods {
		t.Errorf("reprobe overwrote manual path: %v", state3["paths"])
	}
}

func TestManualPathsCanRevertToAuto(t *testing.T) {
	f := newFixture(t)
	c := newClient(t, newTestServer(t, f))
	customMods := filepath.Join(f.root, "custom-mods")
	customWS := filepath.Join(f.root, "custom-workshop")
	writeFile(t, filepath.Join(customMods, "CustomMod", "About", "About.xml"), `<ModMetaData><packageId>custom.mod</packageId><name>Custom</name></ModMetaData>`)
	writeFile(t, filepath.Join(customWS, "100", "About", "About.xml"), `<ModMetaData><packageId>custom.ws</packageId><name>WS</name></ModMetaData>`)

	resp, _, raw := c.do("POST", "/api/config/update", map[string]any{
		"paths":        map[string]any{"localModsDir": customMods},
		"workshopDirs": []string{customWS},
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("manual update: %d %s", resp.StatusCode, raw)
	}
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	paths := state["paths"].(map[string]any)
	manual := paths["manual"].(map[string]any)
	if paths["localModsDir"] != customMods || manual["localModsDir"] != true || manual["workshopDirs"] != true {
		t.Fatalf("manual state wrong: %v", paths)
	}
	// 原始探测默认值不受手动覆盖影响，供回退自动探测使用。
	probe := state["probe"].(map[string]any)
	chosen := probe["chosen"].(map[string]any)
	if chosen["localModsDir"] != filepath.Join(f.gameDir, "Mods") || chosen["gameDir"] != f.gameDir {
		t.Fatalf("probe chosen mutated: %v", chosen)
	}
	if got := toStrings(chosen["workshopDirs"]); len(got) != 1 || got[0] != f.wsDir {
		t.Fatalf("probe chosen workshop = %v", chosen["workshopDirs"])
	}

	// 回退自动探测：清除手动标记并恢复探测值，配置需持久化。
	resp, _, raw = c.do("POST", "/api/config/update", map[string]any{
		"paths": map[string]any{
			"gameDir":      f.gameDir,
			"localModsDir": filepath.Join(f.gameDir, "Mods"),
			"userDataDir":  f.userData,
		},
		"workshopDirs": []string{f.wsDir},
		"manual": map[string]any{
			"gameDir": false, "localModsDir": false, "userDataDir": false, "workshopDirs": false,
		},
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revert update: %d %s", resp.StatusCode, raw)
	}
	checkAuto := func(client *testClient) {
		t.Helper()
		_, st, _ := client.do("GET", "/api/state", nil, nil)
		p := st["paths"].(map[string]any)
		m := p["manual"].(map[string]any)
		if p["localModsDir"] != filepath.Join(f.gameDir, "Mods") {
			t.Fatalf("localModsDir not reverted: %v", p)
		}
		if got := toStrings(p["workshopDirs"]); len(got) != 1 || got[0] != f.wsDir {
			t.Fatalf("workshopDirs not reverted: %v", p)
		}
		for _, key := range []string{"gameDir", "localModsDir", "userDataDir", "workshopDirs"} {
			if m[key] == true {
				t.Fatalf("%s manual flag not cleared: %v", key, p)
			}
		}
	}
	checkAuto(c)
	// 重启后仍保持自动模式，不能被磁盘中的旧手动值覆盖。
	c2 := newClient(t, newTestServer(t, f))
	checkAuto(c2)
	// 自动模式下重新探测不应重新变成手动设置。
	c2.do("POST", "/api/probe/refresh", map[string]any{}, nil)
	checkAuto(c2)
}

func TestStateIncludesProbeCandidates(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	probe, ok := state["probe"].(map[string]any)
	if !ok {
		t.Fatalf("probe missing: %v", state["probe"])
	}
	gameDirs := probe["gameDirs"].([]any)
	if len(gameDirs) == 0 {
		t.Errorf("gameDirs candidates empty")
	}
	gd := gameDirs[0].(map[string]any)
	if gd["path"] == "" || gd["detail"] == "" {
		t.Errorf("candidate shape wrong: %v", gd)
	}
	// 手动输入一个不存在的路径作为候选，验证候选列表会包含多个用户数据目录时展示
	if _, ok := probe["userDataDirs"].([]any); !ok {
		t.Errorf("userDataDirs missing: %v", probe)
	}
}

func TestManualWorkshopDirsSurviveProbeAndRestart(t *testing.T) {
	f := newFixture(t)
	customA := filepath.Join(f.root, "custom workshop A")
	customB := filepath.Join(f.root, "custom workshop B")
	writeFile(t, filepath.Join(customA, "100", "About", "About.xml"), `<ModMetaData><packageId>custom.workshop.a</packageId><name>A</name></ModMetaData>`)
	writeFile(t, filepath.Join(customB, "200", "About", "About.xml"), `<ModMetaData><packageId>custom.workshop.b</packageId><name>B</name></ModMetaData>`)
	c := newClient(t, newTestServer(t, f))
	check := func(wantDirs []string, wantMods int) {
		t.Helper()
		_, state, _ := c.do("GET", "/api/state", nil, nil)
		paths := state["paths"].(map[string]any)
		got := toStrings(paths["workshopDirs"])
		if strings.Join(got, "\n") != strings.Join(wantDirs, "\n") || paths["manual"].(map[string]any)["workshopDirs"] != true {
			t.Fatalf("manual workshop paths = %v, want %v", paths, wantDirs)
		}
		_, mods, _ := c.do("GET", "/api/mods", nil, nil)
		count := 0
		for _, raw := range mods["mods"].([]any) {
			m := raw.(map[string]any)
			if m["source"] == string(rimworld.SourceSteamWorkshop) {
				count++
				if m["packageId"] != "custom.workshop.a" && m["packageId"] != "custom.workshop.b" {
					t.Fatalf("scanned unconfigured workshop mod: %v", m)
				}
			}
		}
		if count != wantMods {
			t.Fatalf("workshop mods = %d, want %d", count, wantMods)
		}
	}
	for _, dirs := range [][]string{{" " + customA + " ", customB, customA, ""}, {}} {
		resp, _, raw := c.do("POST", "/api/config/update", map[string]any{"workshopDirs": dirs}, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("save paths: %d %s", resp.StatusCode, raw)
		}
		var want []string
		if len(dirs) > 0 {
			want = []string{customA, customB}
		}
		check(want, len(want))
		resp, _, _ = c.do("POST", "/api/probe/refresh", map[string]any{}, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("reprobe: %d", resp.StatusCode)
		}
		check(want, len(want))
		c = newClient(t, newTestServer(t, f))
		check(want, len(want))
	}
}

func TestSaveConfirmReasons(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)

	// 1. 进程检测失败 → reason=process_uncertain
	s.Process = &store.ProcessDetector{ListProcesses: func() ([]store.ProcessInfo, error) { return nil, os.ErrPermission }}
	resp, data, _ := c.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld"}}, nil)
	if resp.StatusCode != 409 || data["code"] != "need_confirm" || data["reason"] != "process_uncertain" {
		t.Fatalf("process uncertain: %d %v", resp.StatusCode, data)
	}
	if data["processUncertain"] != true {
		t.Errorf("processUncertain flag missing: %v", data)
	}
	// 确认后可以继续
	resp, data, _ = c.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld"}, "confirmProcessUncertain": true}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("confirmed uncertain save: %d %v", resp.StatusCode, data)
	}
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("bash")}

	// 2. 官方内容缺失 → reason=official_missing
	s.scanRes.Mods = []*rimworld.Mod{{PackageID: "ludeon.rimworld", Source: rimworld.SourceLocal}}
	resp, data, _ = c.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld"}}, nil)
	if resp.StatusCode != 409 || data["reason"] != "official_missing" {
		t.Fatalf("official missing: %d %v", resp.StatusCode, data)
	}
	oc, _ := data["officialCheck"].(map[string]any)
	if oc == nil || len(oc["missing"].([]any)) == 0 {
		t.Errorf("officialCheck missing: %v", data)
	}
	// 3. ModsConfig.xml 不存在 → reason=config_missing
	f2 := newFixture(t)
	os.Remove(store.ModsConfigPath(f2.userData))
	s2 := newTestServer(t, f2)
	c2 := newClient(t, s2)
	c2.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	resp, data, _ = c2.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld", "ludeon.rimworld.royalty"}}, nil)
	if resp.StatusCode != 409 || data["reason"] != "config_missing" {
		t.Fatalf("config missing: %d %v", resp.StatusCode, data)
	}
	oc2, _ := data["officialCheck"].(map[string]any)
	if oc2 == nil || oc2["configMissing"] != true {
		t.Errorf("configMissing flag missing: %v", data)
	}
	// 4. 现有配置损坏 → reason=config_unparseable
	f3 := newFixture(t)
	writeFile(t, store.ModsConfigPath(f3.userData), `<ModsConfigData><broken`)
	s3 := newTestServer(t, f3)
	c3 := newClient(t, s3)
	c3.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	resp, data, _ = c3.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld"}}, nil)
	if resp.StatusCode != 409 || data["reason"] != "config_unparseable" {
		t.Fatalf("config unparseable: %d %v", resp.StatusCode, data)
	}
	// 确认后以新配置保存
	resp, data, _ = c3.do("POST", "/api/save", map[string]any{"activeMods": []string{"ludeon.rimworld"}, "confirmOfficial": true}, nil)
	if resp.StatusCode != 200 || data["saved"] != true {
		t.Fatalf("confirmed unparseable save: %d %v", resp.StatusCode, data)
	}
}

func TestProfileWriteBackupReason(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	_, p, _ := c.do("POST", "/api/profiles", map[string]any{"name": "要写入的方案", "activeMods": []string{"brrainz.harmony", "ludeon.rimworld", "ludeon.rimworld.royalty"}}, nil)
	id := p["id"].(string)

	// 游戏运行中拒绝（顺序无诊断错误，先触发进程检查）
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("RimWorld")}
	resp, data, _ := c.do("POST", "/api/profiles/"+id, map[string]any{"action": "write"}, nil)
	if resp.StatusCode != 409 || data["code"] != "game_running" {
		t.Fatalf("write while running: %d %v", resp.StatusCode, data)
	}
	s.Process = &store.ProcessDetector{ListProcesses: store.ListProcessNames("bash")}
	// 正常写入
	resp, data, _ = c.do("POST", "/api/profiles/"+id, map[string]any{"action": "write"}, nil)
	if resp.StatusCode != 200 || data["written"] != true {
		t.Fatalf("profile write: %d %v", resp.StatusCode, data)
	}
	backups, err := store.ListBackups(s.app)
	if err != nil || len(backups) != 1 || backups[0].Reason != store.ReasonBeforeRestore {
		t.Fatalf("backups = %+v err=%v", backups, err)
	}
	// state 的 activeMods 更新为方案内容
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	if got := strings.Join(toStrings(state["activeMods"]), ","); got != "brrainz.harmony,ludeon.rimworld,ludeon.rimworld.royalty" {
		t.Errorf("active after write = %s", got)
	}
	// 写入过程中 ModsConfig.xml 的 version 和 knownExpansions 保留
	mc, err := rimworld.ReadModsConfig(store.ModsConfigPath(f.userData))
	if err != nil {
		t.Fatal(err)
	}
	if mc.Version != "1.7.5000 rev1275" || len(mc.KnownExpansions) != 1 {
		t.Errorf("metadata lost: %+v", mc)
	}
	// 不存在的方案
	resp, data, _ = c.do("POST", "/api/profiles/no-such", map[string]any{"action": "write"}, nil)
	if resp.StatusCode != 404 {
		t.Errorf("missing profile write: %d %v", resp.StatusCode, data)
	}
}

func TestSaveRequiresConfirmForDiagnosticsErrors(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	// consumer 依赖 dep，但列表把 consumer 放在 dep 前 → 硬依赖违反（诊断错误）
	active := []string{"brrainz.harmony", "ludeon.rimworld", "ludeon.rimworld.royalty", "test.consumer", "test.dep"}
	original, err := os.ReadFile(store.ModsConfigPath(f.userData))
	if err != nil {
		t.Fatal(err)
	}
	resp, data, _ := c.do("POST", "/api/save", map[string]any{"activeMods": active}, nil)
	if resp.StatusCode != 409 || data["reason"] != "diagnostics_error" {
		t.Fatalf("diagnostics confirm: %d %v", resp.StatusCode, data)
	}
	diags, _ := data["diagnostics"].([]any)
	if len(diags) == 0 {
		t.Errorf("diagnostics detail missing: %v", data)
	}
	// 未确认前文件未变
	current, err := os.ReadFile(store.ModsConfigPath(f.userData))
	if err != nil || string(current) != string(original) {
		t.Fatalf("unconfirmed save changed file: %v", err)
	}
	// 确认后写入
	resp, data, _ = c.do("POST", "/api/save", map[string]any{"activeMods": active, "confirmDiagnosticsError": true}, nil)
	if resp.StatusCode != 200 || data["saved"] != true {
		t.Fatalf("confirmed save: %d %v", resp.StatusCode, data)
	}
	// 正确顺序（dep 在 consumer 前）不需要诊断确认
	good := []string{"brrainz.harmony", "ludeon.rimworld", "ludeon.rimworld.royalty", "test.dep", "test.consumer"}
	resp, data, _ = c.do("POST", "/api/save", map[string]any{"activeMods": good}, nil)
	if resp.StatusCode != 200 || data["saved"] != true {
		t.Fatalf("good order save: %d %v", resp.StatusCode, data)
	}
	// 方案直接写入同样经过诊断确认
	_, p, _ := c.do("POST", "/api/profiles", map[string]any{"name": "坏顺序", "activeMods": active}, nil)
	id := p["id"].(string)
	resp, data, _ = c.do("POST", "/api/profiles/"+id, map[string]any{"action": "write"}, nil)
	if resp.StatusCode != 409 || data["reason"] != "diagnostics_error" {
		t.Fatalf("profile write diagnostics confirm: %d %v", resp.StatusCode, data)
	}
}

func TestWriteConfirmationOrder(t *testing.T) {
	for _, target := range []string{"save", "profile"} {
		t.Run(target, func(t *testing.T) {
			f := newFixture(t)
			s := newTestServer(t, f)
			s.Process = &store.ProcessDetector{ListProcesses: func() ([]store.ProcessInfo, error) { return nil, os.ErrPermission }}
			// 同时制造进程不确定、官方内容缺失及诊断错误，验证阻塞顺序。
			var mods []*rimworld.Mod
			for _, m := range s.scanRes.Mods {
				if m.PackageID != "ludeon.rimworld" {
					mods = append(mods, m)
				}
			}
			s.scanRes.Mods = mods
			c := newClient(t, s)
			path := "/api/save"
			body := map[string]any{"activeMods": append([]string(nil), s.activeMods...)}
			if target == "profile" {
				c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
				resp, profile, raw := c.do("POST", "/api/profiles", map[string]any{"name": "多项确认", "activeMods": s.activeMods}, nil)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("create profile: %d %s", resp.StatusCode, raw)
				}
				path = "/api/profiles/" + profile["id"].(string)
				body = map[string]any{"action": "write"}
			}
			original, err := os.ReadFile(store.ModsConfigPath(f.userData))
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range []struct{ reason, confirm string }{
				{"process_uncertain", "confirmProcessUncertain"},
				{"official_missing", "confirmOfficial"},
				{"diagnostics_error", "confirmDiagnosticsError"},
			} {
				resp, result, _ := c.do("POST", path, body, nil)
				if resp.StatusCode != http.StatusConflict || result["reason"] != step.reason {
					t.Fatalf("want %s, got %d %v", step.reason, resp.StatusCode, result)
				}
				current, err := os.ReadFile(store.ModsConfigPath(f.userData))
				if err != nil || string(current) != string(original) {
					t.Fatalf("file changed before final confirmation: %v", err)
				}
				backups, err := store.ListBackups(s.app)
				if err != nil || len(backups) != 0 {
					t.Fatalf("backup created before final confirmation: %v, %v", backups, err)
				}
				body[step.confirm] = true
			}
			resp, result, _ := c.do("POST", path, body, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("confirmed write: %d %v", resp.StatusCode, result)
			}
		})
	}
}

func TestRememberLastProfile(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)
	c.do("POST", "/api/config/update", map[string]any{"firstRunDone": true}, nil)
	_, p, _ := c.do("POST", "/api/profiles", map[string]any{"name": "最近使用", "activeMods": []string{"brrainz.harmony", "ludeon.rimworld"}}, nil)
	id := p["id"].(string)
	// 载入草稿后记录 lastProfile
	c.do("POST", "/api/profiles/"+id, map[string]any{"action": "apply"}, nil)
	_, state, _ := c.do("GET", "/api/state", nil, nil)
	if state["lastProfile"] != id {
		t.Errorf("lastProfile after apply = %v, want %s", state["lastProfile"], id)
	}
	// 持久化到 config.json
	cfg, _, err := store.LoadConfig(s.app.ConfigFile())
	if err != nil || cfg.LastProfile != id {
		t.Errorf("config lastProfile = %q err=%v", cfg.LastProfile, err)
	}
	// 重启后仍在
	s2 := newTestServer(t, f)
	c2 := newClient(t, s2)
	_, state2, _ := c2.do("GET", "/api/state", nil, nil)
	if state2["lastProfile"] != id {
		t.Errorf("lastProfile after restart = %v", state2["lastProfile"])
	}
}
