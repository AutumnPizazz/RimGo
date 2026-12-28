package scan

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rimgo/internal/rimworld"
)

// ModSource 是模组来源。
type ModSource string

const (
	SourceLudeon        ModSource = "LUDEON"
	SourceLocal         ModSource = "LOCAL"
	SourceSteamWorkshop ModSource = "STEAM_WORKSHOP"
)

// Mod 是一个已扫描的模组。
type Mod struct {
	PackageID            string   `json:"packageId"` // 小写
	RawPackageID         string   `json:"rawPackageId"`
	LegacyID             bool     `json:"legacyId"`
	Name                 string   `json:"name"`
	Author               string   `json:"author"`
	Description          string   `json:"description"`
	SupportedVersions    []string `json:"supportedVersions,omitempty"`
	HasSupportedVersions bool     `json:"hasSupportedVersions"`

	Dependencies     []rimworld.Dependency `json:"dependencies,omitempty"`
	LoadAfter        []string              `json:"loadAfter,omitempty"`
	LoadBefore       []string              `json:"loadBefore,omitempty"`
	ForceLoadAfter   []string              `json:"forceLoadAfter,omitempty"`
	ForceLoadBefore  []string              `json:"forceLoadBefore,omitempty"`
	IncompatibleWith []string              `json:"incompatibleWith,omitempty"`

	Source    ModSource `json:"source"`
	Path      string    `json:"path"`
	AboutPath string    `json:"aboutPath"`
	// Disabled 表示只存在 About.xml.disabled（物理禁用）；仍照常解析元数据。
	Disabled bool `json:"disabled"`
	// WorkshopID 是工坊模组目录名（数字字符串）。
	WorkshopID string `json:"workshopId,omitempty"`
	// HasLoadFolders / Has17Block / Has17Content 来自 LoadFolders.xml。
	HasLoadFolders bool `json:"hasLoadFolders"`
	Has17Block     bool `json:"has17Block"`
	Has17Content   bool `json:"has17Content"`
	// PreviewPath 是存在时的 About/Preview.png 路径。
	PreviewPath string `json:"previewPath,omitempty"`

	// Unparseable 表示 About.xml 解析失败或缺少可用元数据。
	Unparseable      bool   `json:"unparseable,omitempty"`
	UnparseableCause string `json:"unparseableCause,omitempty"`
}

// ScanInput 描述要扫描的目录。
type ScanInput struct {
	GameDirs     []string // 每个游戏目录的 Mods/ 和 Data/ 都要扫描
	LocalModDirs []string
	WorkshopDirs []string
}

// ScanResult 是扫描输出。
type ScanResult struct {
	Mods  []*Mod   `json:"mods"`
	Notes []string `json:"notes"`
}

// Scan 扫描官方模块、本地模组与工坊模组。单个模组解析失败不会中断整体扫描。
func Scan(in ScanInput) *ScanResult {
	res := &ScanResult{}
	seenPath := map[string]bool{}
	gameDirs := SortedUnique(in.GameDirs)

	// 官方模块：每个游戏目录的 Data/<模块>
	for _, gd := range gameDirs {
		expansionDefs := readExpansionDefs(filepath.Join(gd, "Data", "Core", "Defs", "Misc", "ExpansionDefs", "ExpansionDefs.xml"))
		entries, err := os.ReadDir(filepath.Join(gd, "Data"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			modDir := filepath.Join(gd, "Data", e.Name())
			mod, err := scanModDir(modDir, SourceLudeon, "", expansionDefs)
			if err != nil {
				res.Notes = append(res.Notes, "官方模块扫描失败: "+modDir+"："+err.Error())
				continue
			}
			if mod == nil {
				continue
			}
			key := filepath.Clean(mod.Path)
			if seenPath[key] {
				continue
			}
			seenPath[key] = true
			res.Mods = append(res.Mods, mod)
		}
	}

	// 本地模组：每个本地 Mods 目录下一级子目录
	localDirs := SortedUnique(in.LocalModDirs)
	for _, md := range localDirs {
		scanModRoot(res, md, SourceLocal, seenPath)
	}

	// 工坊模组：每个工坊目录下数字子目录
	wsDirs := SortedUnique(in.WorkshopDirs)
	for _, wd := range wsDirs {
		entries, err := os.ReadDir(wd)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !isAllDigits(e.Name()) {
				continue
			}
			mod, err := scanModDir(filepath.Join(wd, e.Name()), SourceSteamWorkshop, e.Name(), nil)
			if err != nil {
				res.Notes = append(res.Notes, "工坊模组扫描失败: "+e.Name()+"："+err.Error())
				continue
			}
			if mod == nil {
				continue
			}
			key := filepath.Clean(mod.Path)
			if seenPath[key] {
				continue
			}
			seenPath[key] = true
			res.Mods = append(res.Mods, mod)
		}
	}

	sort.SliceStable(res.Mods, func(i, j int) bool {
		a, b := res.Mods[i], res.Mods[j]
		if a.PackageID != b.PackageID {
			return a.PackageID < b.PackageID
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Path < b.Path
	})
	return res
}

func scanModRoot(res *ScanResult, root string, source ModSource, seenPath map[string]bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		modDir := filepath.Join(root, e.Name())
		mod, err := scanModDir(modDir, source, "", nil)
		if err != nil {
			res.Notes = append(res.Notes, "模组扫描失败: "+modDir+"："+err.Error())
			continue
		}
		if mod == nil {
			continue
		}
		key := filepath.Clean(mod.Path)
		if seenPath[key] {
			continue
		}
		seenPath[key] = true
		res.Mods = append(res.Mods, mod)
	}
}

type expansionInfo struct {
	PackageID   string
	Label       string
	Description string
}

func readExpansionDefs(path string) map[string]expansionInfo {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	root, err := rimworld.ParseXMLTree(data)
	if err != nil {
		return nil
	}
	out := map[string]expansionInfo{}
	for _, def := range root.ChildrenNamed("ExpansionDef") {
		linked := strings.TrimSpace(textOfChild(def, "linkedMod"))
		if linked == "" {
			continue
		}
		out[strings.ToLower(linked)] = expansionInfo{
			PackageID:   linked,
			Label:       strings.TrimSpace(textOfChild(def, "label")),
			Description: textOfChild(def, "description"),
		}
	}
	return out
}

func textOfChild(n *rimworld.XMLNode, name string) string {
	c := n.Child(name)
	if c == nil {
		return ""
	}
	return c.RawText()
}

// scanModDir 扫描单个模组目录。不是模组目录时返回 nil, nil。
func scanModDir(dir string, source ModSource, workshopID string, expansions map[string]expansionInfo) (*Mod, error) {
	aboutDir := filepath.Join(dir, "About")
	active := filepath.Join(aboutDir, "About.xml")
	disabled := filepath.Join(aboutDir, "About.xml.disabled")
	aboutPath := ""
	isDisabled := false
	switch {
	case isFile(active):
		aboutPath = active
	case isFile(disabled):
		aboutPath = disabled
		isDisabled = true
	default:
		return nil, nil
	}

	mod := &Mod{
		Source:     source,
		Path:       dir,
		AboutPath:  aboutPath,
		Disabled:   isDisabled,
		WorkshopID: workshopID,
	}
	preview := filepath.Join(aboutDir, "Preview.png")
	if isFile(preview) {
		mod.PreviewPath = preview
	}

	about, err := rimworld.ParseAboutFile(aboutPath)
	if err != nil {
		// 解析失败：若官方模块可从 ExpansionDefs 兜底恢复基本元数据，则按官方兜底处理。
		if mod, ok := fallbackOfficial(dir, aboutPath, source, workshopID, isDisabled, expansions); ok {
			mod.Unparseable = true
			mod.UnparseableCause = err.Error()
			scanLoadFolders(mod)
			return mod, nil
		}
		mod.Unparseable = true
		mod.UnparseableCause = err.Error()
		// 解析失败的模组也计入扫描结果，供诊断 unparseable_mod 使用。
		mod.PackageID = ""
		mod.Name = filepath.Base(dir)
		scanLoadFolders(mod)
		return mod, nil
	}

	mod.PackageID = about.PackageID
	mod.RawPackageID = about.RawPackageID
	mod.LegacyID = about.LegacyID
	mod.Name = about.Name
	mod.Author = about.Author
	mod.Description = about.Description
	if mod.Name == "" {
		mod.Name = filepath.Base(dir)
	}
	// 官方模块若缺少 name/description，从 ExpansionDefs 兜底。
	if source == SourceLudeon && expansions != nil {
		if info, ok := expansions[strings.ToLower(about.PackageID)]; ok {
			if mod.Name == "" || mod.Name == filepath.Base(dir) {
				if info.Label != "" {
					mod.Name = info.Label
				}
			}
			if mod.Description == "" {
				mod.Description = info.Description
			}
		}
	}
	mod.SupportedVersions = about.SupportedVersions
	mod.HasSupportedVersions = about.HasSupportedVersions
	mod.Dependencies = about.Dependencies
	mod.LoadAfter = about.LoadAfter
	mod.LoadBefore = about.LoadBefore
	mod.ForceLoadAfter = about.ForceLoadAfter
	mod.ForceLoadBefore = about.ForceLoadBefore
	mod.IncompatibleWith = about.IncompatibleWith
	scanLoadFolders(mod)
	return mod, nil
}

func fallbackOfficial(dir, aboutPath string, source ModSource, workshopID string, isDisabled bool, expansions map[string]expansionInfo) (*Mod, bool) {
	if source != SourceLudeon || expansions == nil {
		return nil, false
	}
	// 通过官方模块目录名（如 Core、Royalty）或 ExpansionDefs 中的 defName 匹配不可用，
	// 用目录名对应的标准包名映射兜底。
	folder := strings.ToLower(filepath.Base(dir))
	official := map[string]string{
		"core":     "ludeon.rimworld",
		"royalty":  "ludeon.rimworld.royalty",
		"ideology": "ludeon.rimworld.ideology",
		"biotech":  "ludeon.rimworld.biotech",
		"anomaly":  "ludeon.rimworld.anomaly",
		"odyssey":  "ludeon.rimworld.odyssey",
	}
	pid, ok := official[folder]
	if !ok {
		return nil, false
	}
	info, ok := expansions[pid]
	if !ok {
		return nil, false
	}
	mod := &Mod{
		PackageID:    pid,
		RawPackageID: info.PackageID,
		Name:         info.Label,
		Description:  info.Description,
		Source:       source,
		Path:         dir,
		AboutPath:    aboutPath,
		Disabled:     isDisabled,
		WorkshopID:   workshopID,
	}
	if mod.Name == "" {
		mod.Name = filepath.Base(dir)
	}
	return mod, true
}

func scanLoadFolders(mod *Mod) {
	lfPath := filepath.Join(mod.Path, "LoadFolders.xml")
	if !isFile(lfPath) {
		return
	}
	lf, err := rimworld.ParseLoadFoldersFile(lfPath)
	if err != nil {
		return
	}
	mod.HasLoadFolders = true
	mod.Has17Block = lf.Has17Block()
	mod.Has17Content = lf.Has17Content()
}
