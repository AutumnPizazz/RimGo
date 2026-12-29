package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEmbeddedAssetsPresent 确认页面、脚本和样式都被内嵌且能通过静态路由访问。
func TestEmbeddedAssetsPresent(t *testing.T) {
	f := newFixture(t)
	s := newTestServer(t, f)
	c := newClient(t, s)

	req, _ := http.NewRequest("GET", c.ts.URL+"/", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body := new(strings.Builder)
	_, _ = readAllInto(body, resp)
	if resp.StatusCode != 200 || !strings.Contains(body.String(), "window.RIMGO_TOKEN") {
		t.Errorf("index status=%d", resp.StatusCode)
	}
	// 页面不应引用外部 CDN
	if strings.Contains(body.String(), "http://") || strings.Contains(body.String(), "https://") {
		t.Errorf("index references external resource")
	}
	for _, asset := range []string{"app.js", "workspace.js", "diagnostics.js", "ui.js", "style.css"} {
		req, _ := http.NewRequest("GET", c.ts.URL+"/static/"+asset, nil)
		req.Host = strings.TrimPrefix(c.ts.URL, "http://")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 {
			t.Errorf("asset %s status=%d", asset, resp.StatusCode)
		}
		data, _ := readAllBytes(resp)
		if len(data) == 0 {
			t.Errorf("asset %s empty", asset)
		}
	}
	// 路径穿越被拒绝
	req, _ = http.NewRequest("GET", c.ts.URL+"/static/../embed.go", nil)
	req.Host = strings.TrimPrefix(c.ts.URL, "http://")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 404 && resp.StatusCode != 400 {
		t.Errorf("traversal status=%d", resp.StatusCode)
	}
}

func readAllInto(b *strings.Builder, resp *http.Response) (int64, error) {
	data, err := readAllBytes(resp)
	b.Write(data)
	return int64(len(data)), err
}

func readAllBytes(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	var out []byte
	buf := make([]byte, 32*1024)
	for {
		n, err := resp.Body.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err.Error() == "EOF" {
				return out, nil
			}
			return out, err
		}
	}
}

// TestStaticEmbedMatchesDisk 确认内嵌资源与 web/ 目录源码一致，避免改源码忘记同步。
func TestStaticEmbedMatchesDisk(t *testing.T) {
	for _, name := range []string{"index.html", "app.js", "workspace.js", "diagnostics.js", "ui.js", "style.css"} {
		embedded, err := webFS.ReadFile("web/" + name)
		if err != nil {
			t.Fatalf("embedded %s: %v", name, err)
		}
		disk, err := os.ReadFile(filepath.Join("web", name))
		if err != nil {
			t.Fatalf("disk %s: %v", name, err)
		}
		if string(embedded) != string(disk) {
			t.Errorf("%s differs from embedded copy", name)
		}
	}
}
