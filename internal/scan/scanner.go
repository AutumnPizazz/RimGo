package scan

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rimgo/internal/rimworld"
)

// ModSource 与 Mod 复用领域层定义。
type ModSource = rimworld.ModSource

const (
	SourceLudeon        = rimworld.SourceLudeon
	SourceLocal         = rimworld.SourceLocal
	SourceSteamWorkshop = rimworld.SourceSteamWorkshop
)

// Mod 是已扫描模组在 scan 包的别名。
type Mod = rimworld.Mod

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
		officialVersion := ""
		if version, ok := readVersionTxt(gd); ok {
			officialVersion = gameMajorMinor(version)
		}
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
				// 官方模块缺失 About.xml 时回退 ExpansionDefs.xml 取 packageId、名称和描述。
				if fb, ok := fallbackOfficial(modDir, filepath.Join(modDir, "About", "About.xml"), SourceLudeon, "", false, expansionDefs); ok {
					fb.HasLoadFolders = false
					scanLoadFolders(fb)
					mod = fb
				}
			}
			if mod == nil {
				continue
			}
			// 官方模块版本跟随游戏本体；Core 的 About.xml 通常不声明 supportedVersions。
			if officialVersion != "" && !mod.HasSupportedVersions {
				mod.HasSupportedVersions = true
				mod.SupportedVersions = []string{officialVersion}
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

// gameMajorMinor 从 Version.txt（如 1.7.5041 rev1065）提取主次版本号。
func gameMajorMinor(version string) string {
	v := strings.TrimSpace(strings.TrimPrefix(version, "\xEF\xBB\xBF"))
	if i := strings.IndexAny(v, " \t\r\n"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return ""
	}
	major, minor := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if major == "" || minor == "" {
		return ""
	}
	for _, part := range []string{major, minor} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return ""
			}
		}
	}
	return major + "." + minor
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
