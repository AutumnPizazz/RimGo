package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"rimgo/internal/rimworld"
)

// cacheSchema 变更扫描结果解释规则时递增，强制旧缓存重新扫描。
const cacheSchema = 2

// Cache 是扫描结果缓存，带每个目录的 mtime 指纹。
type Cache struct {
	// Schema 是缓存结构/解释版本。
	Schema int `json:"schema"`
	// Stamp 是目录路径到修改时间的映射，任意一项变化即缓存失效。
	Stamp map[string]int64 `json:"stamp"`
	Mods  []*rimworld.Mod  `json:"mods"`
	Notes []string         `json:"notes,omitempty"`
}

// fingerprint 计算输入目录及其下一级子目录的 mtime 指纹。
func fingerprint(in ScanInput) map[string]int64 {
	stamp := map[string]int64{}
	addDir := func(dir string) {
		dir = filepath.Clean(dir)
		if dir == "" || dir == "." {
			return
		}
		info, err := os.Stat(dir)
		if err != nil {
			stamp[dir] = -1
			return
		}
		stamp[dir] = info.ModTime().UnixNano()
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			if si, err := os.Stat(sub); err == nil {
				stamp[sub] = si.ModTime().UnixNano()
				about := filepath.Join(sub, "About")
				if ai, err := os.Stat(about); err == nil {
					stamp[about] = ai.ModTime().UnixNano()
					for _, name := range []string{"About.xml", "About.xml.disabled"} {
						if fi, err := os.Stat(filepath.Join(about, name)); err == nil {
							stamp[filepath.Join(about, name)] = fi.ModTime().UnixNano()
						}
					}
				}
				if fi, err := os.Stat(filepath.Join(sub, "LoadFolders.xml")); err == nil {
					stamp[filepath.Join(sub, "LoadFolders.xml")] = fi.ModTime().UnixNano()
				}
			}
		}
	}
	for _, gd := range in.GameDirs {
		addDir(gd)
		addDir(filepath.Join(gd, "Data"))
		addDir(filepath.Join(gd, "Mods"))
	}
	for _, md := range in.LocalModDirs {
		addDir(md)
	}
	for _, wd := range in.WorkshopDirs {
		addDir(wd)
	}
	return stamp
}

func stampEqual(a, b map[string]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// LoadCache 读取缓存文件；不存在或损坏时返回 nil。
func LoadCache(path string) *Cache {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var c Cache
	if err := json.Unmarshal(data, &c); err != nil || c.Stamp == nil || c.Schema != cacheSchema {
		return nil
	}
	return &c
}

// SaveCache 原子写入缓存文件。
func SaveCache(path string, c *Cache) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ScanCached 在缓存有效时直接返回缓存结果，否则重新扫描并写回缓存。
// 返回结果和是否命中缓存。
func ScanCached(in ScanInput, cachePath string) (*ScanResult, bool) {
	if cachePath == "" {
		return Scan(in), false
	}
	stamp := fingerprint(in)
	if cached := LoadCache(cachePath); cached != nil && stampEqual(cached.Stamp, stamp) {
		return &ScanResult{Mods: cached.Mods, Notes: cached.Notes}, true
	}
	res := Scan(in)
	_ = SaveCache(cachePath, &Cache{Schema: cacheSchema, Stamp: stamp, Mods: res.Mods, Notes: res.Notes})
	return res, false
}

// SortedStampKeys 返回排序后的指纹键，便于调试。
func (c *Cache) SortedStampKeys() []string {
	out := make([]string, 0, len(c.Stamp))
	for k := range c.Stamp {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
