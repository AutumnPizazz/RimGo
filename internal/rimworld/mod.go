package rimworld

import (
	"sort"
	"strings"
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

	Dependencies     []Dependency `json:"dependencies,omitempty"`
	LoadAfter        []string     `json:"loadAfter,omitempty"`
	LoadBefore       []string     `json:"loadBefore,omitempty"`
	ForceLoadAfter   []string     `json:"forceLoadAfter,omitempty"`
	ForceLoadBefore  []string     `json:"forceLoadBefore,omitempty"`
	IncompatibleWith []string     `json:"incompatibleWith,omitempty"`

	Source     ModSource `json:"source"`
	Path       string    `json:"path"`
	AboutPath  string    `json:"aboutPath"`
	Disabled   bool      `json:"disabled"`
	WorkshopID string    `json:"workshopId,omitempty"`

	HasLoadFolders bool   `json:"hasLoadFolders"`
	Has17Block     bool   `json:"has17Block"`
	Has17Content   bool   `json:"has17Content"`
	PreviewPath    string `json:"previewPath,omitempty"`

	Unparseable      bool   `json:"unparseable,omitempty"`
	UnparseableCause string `json:"unparseableCause,omitempty"`
}

// NormalizeID 把 packageId 规范化为比较用的小写形式，并去掉 RimWorld 支持的 _steam 后缀。
func NormalizeID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	return strings.TrimSuffix(id, "_steam")
}

// HasSteamSuffix 判断原始 ID 是否带 _steam 后缀（忽略大小写）。
func HasSteamSuffix(id string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(id)), "_steam")
}

func sourceRankForBare(s ModSource) int {
	switch s {
	case SourceLudeon:
		return 0
	case SourceLocal:
		return 1
	case SourceSteamWorkshop:
		return 2
	}
	return 3
}

// SelectModCopy 按 _steam 后缀与来源优先级选择 packageId 对应的副本：
// 裸 ID 优先级 LUDEON → LOCAL → STEAM_WORKSHOP；带 _steam 时工坊副本优先；
// 同来源有多个副本时按路径稳定排序取第一个。
func SelectModCopy(copies []*Mod, steamSuffix bool) *Mod {
	if len(copies) == 0 {
		return nil
	}
	rank := func(m *Mod) int {
		if !steamSuffix {
			return sourceRankForBare(m.Source)
		}
		switch m.Source {
		case SourceSteamWorkshop:
			return 0
		case SourceLudeon:
			return 1
		case SourceLocal:
			return 2
		}
		return 3
	}
	sorted := make([]*Mod, len(copies))
	copy(sorted, copies)
	sort.SliceStable(sorted, func(i, j int) bool {
		ri, rj := rank(sorted[i]), rank(sorted[j])
		if ri != rj {
			return ri < rj
		}
		return sorted[i].Path < sorted[j].Path
	})
	return sorted[0]
}

// IndexMods 按规范化 packageId 分组所有已扫描模组（忽略无法解析或空 ID）。
func IndexMods(mods []*Mod) map[string][]*Mod {
	idx := map[string][]*Mod{}
	for _, m := range mods {
		if m == nil || m.PackageID == "" || m.Unparseable {
			continue
		}
		key := NormalizeID(m.PackageID)
		idx[key] = append(idx[key], m)
	}
	return idx
}

// ResolveActive 为启用列表中的每个 ID 选择对应的模组副本。
// 返回 key 为规范化基础 ID 的映射，以及找不到模组的原始 ID 列表。
func ResolveActive(mods []*Mod, activeIDs []string) (map[string]*Mod, []string) {
	idx := IndexMods(mods)
	resolved := map[string]*Mod{}
	var missing []string
	for _, raw := range activeIDs {
		key := NormalizeID(raw)
		if key == "" {
			continue
		}
		if _, done := resolved[key]; done {
			continue
		}
		copies := idx[key]
		chosen := SelectModCopy(copies, HasSteamSuffix(raw))
		if chosen == nil {
			missing = append(missing, raw)
			continue
		}
		resolved[key] = chosen
	}
	return resolved, missing
}
