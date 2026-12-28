package rimworld

import (
	"fmt"
	"sort"
	"strings"
)

// Severity 是诊断严重级别。
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// Diagnostic 是一条结构化诊断发现。
type Diagnostic struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Mods     []string `json:"mods,omitempty"`
	Message  string   `json:"message"`
	Detail   string   `json:"detail,omitempty"`
	// Source 是发现来源字段或路径，如 "About.xml:loadAfter" 或具体文件路径。
	Source string `json:"source,omitempty"`
}

// versionTuple 解析 "1.7" 之类的版本串为主次版本号。
func versionTuple(s string) (int, int, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(s), "v"))
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return 0, 0, false
	}
	major, minor := 0, 0
	if _, err := fmt.Sscanf(parts[0], "%d", &major); err != nil {
		return 0, 0, false
	}
	if len(parts) >= 2 {
		if _, err := fmt.Sscanf(parts[1], "%d", &minor); err != nil {
			return 0, 0, false
		}
	}
	return major, minor, true
}

func versionAtLeast16(s string) bool {
	major, minor, ok := versionTuple(s)
	if !ok {
		return false
	}
	return major > 1 || (major == 1 && minor >= 6)
}

func supported17(list []string) bool {
	for _, v := range list {
		major, minor, ok := versionTuple(v)
		if ok && major == 1 && minor == 7 {
			return true
		}
	}
	return false
}

// DiagnoseStatic 计算与当前顺序无关的静态诊断：
// duplicate_package_id、missing_mod、unparseable_mod、unsupported_version、
// unknown_version、legacy_package_id、missing_dependency、incompatible。
func DiagnoseStatic(activeIDs []string, mods []*Mod) []Diagnostic {
	var diags []Diagnostic
	idx := IndexMods(mods)

	// duplicate_package_id：所有已扫描模组中同一 packageId 出现多个副本。
	var dupKeys []string
	for key, copies := range idx {
		if len(copies) > 1 {
			dupKeys = append(dupKeys, key)
		}
	}
	sort.Strings(dupKeys)
	for _, key := range dupKeys {
		copies := idx[key]
		paths := make([]string, 0, len(copies))
		for _, c := range copies {
			paths = append(paths, c.Path)
		}
		sort.Strings(paths)
		diags = append(diags, Diagnostic{
			Code:     "duplicate_package_id",
			Severity: SeverityWarning,
			Mods:     []string{key},
			Message:  fmt.Sprintf("发现 %d 个模组使用相同的 packageId：%s", len(copies), key),
			Detail:   strings.Join(paths, "; "),
			Source:   "扫描结果",
		})
	}

	// unparseable_mod：所有扫描到的无法解析模组。
	for _, m := range mods {
		if m == nil || !m.Unparseable {
			continue
		}
		diags = append(diags, Diagnostic{
			Code:     "unparseable_mod",
			Severity: SeverityWarning,
			Mods:     nonEmptyID(m.PackageID),
			Message:  fmt.Sprintf("无法解析模组 %s 的 About.xml", m.Name),
			Detail:   m.UnparseableCause,
			Source:   m.AboutPath,
		})
	}

	resolved, missing := ResolveActive(mods, activeIDs)
	activeSet := map[string]bool{}
	for _, raw := range activeIDs {
		if key := NormalizeID(raw); key != "" {
			activeSet[key] = true
		}
	}
	missingSet := map[string]bool{}
	for _, raw := range missing {
		if missingSet[raw] {
			continue
		}
		missingSet[raw] = true
		diags = append(diags, Diagnostic{
			Code:     "missing_mod",
			Severity: SeverityWarning,
			Mods:     []string{raw},
			Message:  fmt.Sprintf("启用列表中的模组 %s 找不到对应目录", raw),
			Detail:   "可能已取消订阅或未安装，该 ID 会原样保留在启用列表中",
			Source:   "ModsConfig.xml:activeMods",
		})
	}

	// 逐模组检查版本、旧式 ID、依赖、不兼容。
	activeKeys := make([]string, 0, len(resolved))
	for key := range resolved {
		activeKeys = append(activeKeys, key)
	}
	sort.Strings(activeKeys)
	seenDiag := map[string]bool{}
	addOnce := func(d Diagnostic) {
		key := d.Code + "|" + strings.Join(d.Mods, ",") + "|" + d.Detail
		if seenDiag[key] {
			return
		}
		seenDiag[key] = true
		diags = append(diags, d)
	}

	for _, key := range activeKeys {
		m := resolved[key]
		if m.LegacyID {
			addOnce(Diagnostic{
				Code:     "legacy_package_id",
				Severity: SeverityInfo,
				Mods:     []string{m.PackageID},
				Message:  fmt.Sprintf("模组 %s 没有 packageId，使用了按旧规则生成的 ID", m.Name),
				Detail:   m.PackageID,
				Source:   m.AboutPath,
			})
		}
		if m.HasSupportedVersions {
			if !supported17(m.SupportedVersions) {
				sev := SeverityError
				for _, v := range m.SupportedVersions {
					if versionAtLeast16(v) {
						sev = SeverityWarning
						break
					}
				}
				addOnce(Diagnostic{
					Code:     "unsupported_version",
					Severity: sev,
					Mods:     []string{m.PackageID},
					Message:  fmt.Sprintf("模组 %s 不支持 RimWorld 1.7", m.Name),
					Detail:   "supportedVersions: " + strings.Join(m.SupportedVersions, ", "),
					Source:   m.AboutPath,
				})
			}
		} else {
			addOnce(Diagnostic{
				Code:     "unknown_version",
				Severity: SeverityInfo,
				Mods:     []string{m.PackageID},
				Message:  fmt.Sprintf("模组 %s 未声明支持的版本", m.Name),
				Detail:   "无法判断是否兼容 1.7",
				Source:   m.AboutPath,
			})
		}

		// 依赖
		for _, dep := range m.Dependencies {
			if depSatisfied(dep, activeSet, mods) {
				continue
			}
			alts := append([]string{dep.PackageID}, dep.AlternativeIDs...)
			addOnce(Diagnostic{
				Code:     "missing_dependency",
				Severity: SeverityError,
				Mods:     []string{m.PackageID},
				Message:  fmt.Sprintf("模组 %s 依赖 %s，但该依赖未安装或未启用", m.Name, strings.Join(alts, " / ")),
				Detail:   strings.Join(alts, ", "),
				Source:   m.AboutPath + ":modDependencies",
			})
		}

		// 不兼容
		for _, other := range m.IncompatibleWith {
			otherKey := NormalizeID(other)
			if otherKey == "" || otherKey == m.PackageID {
				continue
			}
			if !activeSet[otherKey] {
				continue
			}
			// 避免双向重复报告，只保留按字典序去重的一条。
			pair := []string{m.PackageID, otherKey}
			sort.Strings(pair)
			addOnce(Diagnostic{
				Code:     "incompatible",
				Severity: SeverityWarning,
				Mods:     pair,
				Message:  fmt.Sprintf("模组 %s 与 %s 声明不兼容", pair[0], pair[1]),
				Detail:   "同时启用可能出错",
				Source:   m.AboutPath + ":incompatibleWith",
			})
		}
	}

	return diags
}

func nonEmptyID(id string) []string {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	return []string{id}
}

// depSatisfied 判断依赖是否被某个已启用模组满足（替代 ID 命中任意一个即可）。
func depSatisfied(dep Dependency, activeSet map[string]bool, mods []*Mod) bool {
	candidates := append([]string{dep.PackageID}, dep.AlternativeIDs...)
	for _, c := range candidates {
		if activeSet[NormalizeID(c)] {
			return true
		}
	}
	return false
}

// SortDiagnostics 按严重级别（错误 → 警告 → 提示）稳定排序。
func SortDiagnostics(diags []Diagnostic) {
	rank := map[Severity]int{SeverityError: 0, SeverityWarning: 1, SeverityInfo: 2}
	sort.SliceStable(diags, func(i, j int) bool {
		ri, rj := rank[diags[i].Severity], rank[diags[j].Severity]
		if ri != rj {
			return ri < rj
		}
		if diags[i].Code != diags[j].Code {
			return diags[i].Code < diags[j].Code
		}
		return strings.Join(diags[i].Mods, ",") < strings.Join(diags[j].Mods, ",")
	})
}
