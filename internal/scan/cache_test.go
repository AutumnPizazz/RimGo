package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanCachedHitAndInvalidate(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	makeGameDir(t, game)
	local := filepath.Join(game, "Mods")
	writeAbout(t, filepath.Join(local, "ModA"), `<ModMetaData><packageId>a.mod</packageId><name>A</name></ModMetaData>`)
	cachePath := filepath.Join(root, "cache", "mods.json")
	in := ScanInput{GameDirs: []string{game}, LocalModDirs: []string{local}}

	res1, hit1 := ScanCached(in, cachePath)
	if hit1 || len(res1.Mods) != 1 {
		t.Fatalf("first scan hit=%v mods=%d", hit1, len(res1.Mods))
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
	res2, hit2 := ScanCached(in, cachePath)
	if !hit2 || len(res2.Mods) != 1 {
		t.Fatalf("second scan should hit cache: hit=%v mods=%d", hit2, len(res2.Mods))
	}
	// 新增模组后缓存失效
	time.Sleep(10 * time.Millisecond)
	writeAbout(t, filepath.Join(local, "ModB"), `<ModMetaData><packageId>b.mod</packageId><name>B</name></ModMetaData>`)
	res3, hit3 := ScanCached(in, cachePath)
	if hit3 || len(res3.Mods) != 2 {
		t.Fatalf("after add: hit=%v mods=%d", hit3, len(res3.Mods))
	}
	// 修改现有 About.xml 后缓存失效
	time.Sleep(10 * time.Millisecond)
	writeAbout(t, filepath.Join(local, "ModA"), `<ModMetaData><packageId>a.mod</packageId><name>A2</name></ModMetaData>`)
	res4, hit4 := ScanCached(in, cachePath)
	if hit4 {
		t.Fatal("about change should invalidate cache")
	}
	found := false
	for _, m := range res4.Mods {
		if m.PackageID == "a.mod" && m.Name == "A2" {
			found = true
		}
	}
	if !found {
		t.Errorf("updated metadata not picked up: %+v", res4.Mods)
	}
	// 缓存文件损坏时安全回退重新扫描
	os.WriteFile(cachePath, []byte("{broken"), 0o644)
	res5, hit5 := ScanCached(in, cachePath)
	if hit5 || len(res5.Mods) != 2 {
		t.Fatalf("corrupt cache: hit=%v mods=%d", hit5, len(res5.Mods))
	}
}
