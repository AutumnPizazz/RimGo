package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewEndpoint(t *testing.T) {
	f := newFixture(t)
	// 给一个本地模组加 Preview.png（1x1 透明 PNG）
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	writeFile(t, filepath.Join(f.modsDir, "DepMod", "About", "Preview.png"), string(png))
	writeFile(t, filepath.Join(f.modsDir, "DepMod", "About", "secret.txt"), "not an image")
	s := newTestServer(t, f)
	c := newClient(t, s)

	// 有预览图的模组返回 image/png
	req, _ := http.NewRequest("GET", c.ts.URL+"/api/preview?packageId=test.dep", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := readAllBytes(resp)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("preview status=%d ct=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if string(data) != string(png) {
		t.Errorf("preview bytes mismatch")
	}
	// 无预览图返回 404
	req, _ = http.NewRequest("GET", c.ts.URL+"/api/preview?packageId=test.consumer", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 404 {
		t.Errorf("missing preview status=%d", resp.StatusCode)
	}
	// 缺少参数
	req, _ = http.NewRequest("GET", c.ts.URL+"/api/preview", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 400 {
		t.Errorf("missing param status=%d", resp.StatusCode)
	}
	// 不存在模组
	req, _ = http.NewRequest("GET", c.ts.URL+"/api/preview?packageId=no.such", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 404 {
		t.Errorf("unknown mod status=%d", resp.StatusCode)
	}
}

func TestWithinRoots(t *testing.T) {
	roots := []string{"/game/Mods", "/steam/workshop/content/294100"}
	cases := []struct {
		path string
		want bool
	}{
		{"/game/Mods/a/About/Preview.png", true},
		{"/steam/workshop/content/294100/123/About/Preview.png", true},
		{"/game/Mods/../../etc/passwd", false},
		{"/etc/passwd", false},
		{"/game/Mods2/x.png", false},
	}
	for _, c := range cases {
		if got := withinRoots(c.path, roots); got != c.want {
			t.Errorf("withinRoots(%s) = %v, want %v", c.path, got, c.want)
		}
	}
	// 手工改路径后，扫描结果里的模组仍在允许根目录内
	f := newFixture(t)
	s := newTestServer(t, f)
	s.mu.RLock()
	roots = s.allowedRootsLocked()
	s.mu.RUnlock()
	if !withinRoots(filepath.Join(f.modsDir, "Harmony", "About", "Preview.png"), roots) {
		t.Errorf("scanned mod preview should be within roots: %v", roots)
	}
	// 未配置任何路径时拒绝
	if withinRoots("/anywhere/x.png", nil) {
		t.Error("empty roots should reject")
	}
	// 符号链接逃逸：链到根目录之外不应通过校验
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(f.modsDir, "Harmony", "About")
	linkPath := filepath.Join(linkDir, "link.png")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skip("无法创建符号链接")
	}
	if withinRoots(linkPath, roots) {
		t.Error("symlink pointing outside roots should be rejected")
	}
	// 指向根目录内部的符号链接仍允许
	inside := filepath.Join(f.modsDir, "Harmony", "About", "real.png")
	if err := os.WriteFile(inside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	insideLink := filepath.Join(linkDir, "inside-link.png")
	if err := os.Symlink(inside, insideLink); err != nil {
		t.Skip("无法创建符号链接")
	}
	if !withinRoots(insideLink, roots) {
		t.Error("symlink inside roots should be allowed")
	}
}

func TestPreviewUsesPreferredCopy(t *testing.T) {
	f := newFixture(t)
	steam := filepath.Join(f.wsDir, "67890", "About")
	writeFile(t, filepath.Join(steam, "About.xml"), `<ModMetaData><packageId>test.dep</packageId><name>Steam Dep</name></ModMetaData>`)
	writeFile(t, filepath.Join(f.modsDir, "DepMod", "About", "Preview.png"), "local preview")
	writeFile(t, filepath.Join(steam, "Preview.png"), "steam preview")
	c := newClient(t, newTestServer(t, f))
	for _, test := range []struct{ id, want string }{{"test.dep", "local preview"}, {"test.dep_steam", "steam preview"}} {
		resp, _, body := c.do("GET", "/api/preview?packageId="+test.id, nil, nil)
		if resp.StatusCode != http.StatusOK || body != test.want {
			t.Fatalf("%s: status=%d body=%q", test.id, resp.StatusCode, body)
		}
	}
	if err := os.Remove(filepath.Join(f.modsDir, "DepMod", "About", "Preview.png")); err != nil {
		t.Fatal(err)
	}
	// 首选副本缺图时不能借用另一个副本的图冒充。
	resp, _, _ := c.do("GET", "/api/preview?packageId=test.dep", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("首选副本缺图: status=%d", resp.StatusCode)
	}
}
