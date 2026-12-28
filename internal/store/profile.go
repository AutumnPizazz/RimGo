package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Profile 是一份保存下来的配置方案（启用列表及元数据），不等于游戏当前生效的 ModsConfig.xml。
type Profile struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Version         string    `json:"version"`
	ActiveMods      []string  `json:"activeMods"`
	KnownExpansions []string  `json:"knownExpansions"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// ProfileSummary 是方案列表中的摘要。
type ProfileSummary struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Count     int       `json:"count"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ListProfiles 列出所有配置方案，按更新时间从新到旧。
func ListProfiles(app AppPaths) ([]ProfileSummary, error) {
	entries, err := os.ReadDir(app.ProfilesDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ProfileSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p, err := loadProfileFile(filepath.Join(app.ProfilesDir(), e.Name()))
		if err != nil {
			continue
		}
		out = append(out, ProfileSummary{ID: p.ID, Name: p.Name, Count: len(p.ActiveMods), UpdatedAt: p.UpdatedAt})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func profilePath(app AppPaths, id string) (string, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || id != filepath.Base(id) {
		return "", fmt.Errorf("非法方案 ID: %s", id)
	}
	return filepath.Join(app.ProfilesDir(), id+".json"), nil
}

func loadProfileFile(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.ID == "" {
		p.ID = strings.TrimSuffix(filepath.Base(path), ".json")
	}
	return &p, nil
}

// LoadProfile 读取单个方案。
func LoadProfile(app AppPaths, id string) (*Profile, error) {
	path, err := profilePath(app, id)
	if err != nil {
		return nil, err
	}
	return loadProfileFile(path)
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("p%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// SaveProfile 新建方案；ID 为空时生成新 ID。名称重复时允许（ID 唯一）。
func SaveProfile(app AppPaths, p *Profile) error {
	if p == nil {
		return errors.New("方案为空")
	}
	if p.ID == "" {
		p.ID = newID()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	p.UpdatedAt = time.Now()
	path, err := profilePath(app, p.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(app.ProfilesDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(path, data, 0o644)
}

// DeleteProfile 删除方案文件。
func DeleteProfile(app AppPaths, id string) error {
	path, err := profilePath(app, id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// RenameProfile 重命名方案。
func RenameProfile(app AppPaths, id, name string) (*Profile, error) {
	p, err := LoadProfile(app, id)
	if err != nil {
		return nil, err
	}
	p.Name = name
	if err := SaveProfile(app, p); err != nil {
		return nil, err
	}
	return p, nil
}

// DuplicateProfile 复制方案。
func DuplicateProfile(app AppPaths, id, newName string) (*Profile, error) {
	p, err := LoadProfile(app, id)
	if err != nil {
		return nil, err
	}
	if newName == "" {
		newName = p.Name + "（副本）"
	}
	cp := &Profile{
		Name:            newName,
		Version:         p.Version,
		ActiveMods:      append([]string(nil), p.ActiveMods...),
		KnownExpansions: append([]string(nil), p.KnownExpansions...),
	}
	if err := SaveProfile(app, cp); err != nil {
		return nil, err
	}
	return cp, nil
}

// ExportProfileJSON 导出 RimSort JSON 格式（version、activeMods、knownExpansions）。
func ExportProfileJSON(p *Profile) ([]byte, error) {
	doc := map[string]any{
		"version":         p.Version,
		"activeMods":      p.ActiveMods,
		"knownExpansions": p.KnownExpansions,
	}
	return json.MarshalIndent(doc, "", "  ")
}

// ImportResult 是导入方案文件的结果。
type ImportResult struct {
	// Format 是识别出的来源格式：rimsort_json / mods_config_xml / rml / rws。
	Format          string   `json:"format"`
	GameVersion     string   `json:"gameVersion,omitempty"`
	ActiveMods      []string `json:"activeMods"`
	KnownExpansions []string `json:"knownExpansions"`
	Warnings        []string `json:"warnings,omitempty"`
}

// ImportProfileData 解析 RimSort JSON 或 RimWorld XML 列表（ModsConfigData、.rml、.rws 存档中的 modIds）。
func ImportProfileData(filename string, data []byte) (*ImportResult, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(data), "\xEF\xBB\xBF"))
	if trimmed == "" {
		return nil, errors.New("文件为空")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if strings.HasPrefix(trimmed, "{") {
		return parseImportJSON(trimmed)
	}
	if strings.HasPrefix(trimmed, "<") {
		return parseImportXML(trimmed, ext)
	}
	return nil, errors.New("无法识别的方案格式：只接受 RimSort JSON 或 RimWorld XML 列表")
}

func parseImportJSON(s string) (*ImportResult, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		return nil, fmt.Errorf("JSON 解析失败: %w", err)
	}
	version, hasVersion := doc["version"]
	active, hasActive := doc["activeMods"]
	if !hasVersion || !hasActive {
		return nil, errors.New("RimSort JSON 必须包含 version 和 activeMods 字段")
	}
	res := &ImportResult{Format: "rimsort_json"}
	res.GameVersion = fmt.Sprint(version)
	res.ActiveMods = normalizeAnyList(active)
	res.KnownExpansions = normalizeAnyList(doc["knownExpansions"])
	return res, nil
}

func normalizeAnyList(v any) []string {
	var out []string
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) != "" {
			out = append(out, strings.TrimSpace(t))
		}
	case []any:
		for _, item := range t {
			switch it := item.(type) {
			case string:
				if strings.TrimSpace(it) != "" {
					out = append(out, strings.TrimSpace(it))
				}
			default:
				out = append(out, normalizeAnyList(it)...)
			}
		}
	case map[string]any:
		if li, ok := t["li"]; ok {
			return normalizeAnyList(li)
		}
	}
	return out
}

func parseImportXML(s, ext string) (*ImportResult, error) {
	// 复用领域层的通用 XML 树解析
	root, err := parseXMLForImport(s)
	if err != nil {
		return nil, err
	}
	res := &ImportResult{}
	switch {
	case ext == ".rws":
		res.Format = "rws"
	case ext == ".rml":
		res.Format = "rml"
	default:
		res.Format = "mods_config_xml"
	}
	if strings.EqualFold(root.name, "ModsConfigData") {
		res.Format = "mods_config_xml"
		res.GameVersion = root.childText("version")
		res.ActiveMods = root.childList("activeMods")
		res.KnownExpansions = root.childList("knownExpansions")
		return res, nil
	}
	// .rws 存档或 .rml：在文档任意位置查找 modIds 列表
	var findModIds func(n *importNode) []string
	findModIds = func(n *importNode) []string {
		if strings.EqualFold(n.name, "modIds") {
			if items := n.listItems(); len(items) > 0 {
				return items
			}
		}
		for _, c := range n.children {
			if got := findModIds(c); len(got) > 0 {
				return got
			}
		}
		return nil
	}
	res.ActiveMods = findModIds(root)
	if len(res.ActiveMods) == 0 {
		return nil, errors.New("XML 中找不到 activeMods 或 modIds 列表")
	}
	if res.GameVersion == "" {
		var findVersion func(n *importNode) string
		findVersion = func(n *importNode) string {
			if v := n.childText("version"); v != "" {
				return v
			}
			for _, c := range n.children {
				if v := findVersion(c); v != "" {
					return v
				}
			}
			return ""
		}
		res.GameVersion = findVersion(root)
	}
	return res, nil
}
