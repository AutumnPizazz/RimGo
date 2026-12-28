package rimworld

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Dependency 表示 About.xml 中的一条模组依赖。
type Dependency struct {
	PackageID      string
	AlternativeIDs []string
	DisplayName    string
}

// About 是从 About.xml（或 About.xml.disabled、官方 ExpansionDefs 兜底）解析出的元数据。
type About struct {
	PackageID            string // 小写，用于比较
	RawPackageID         string // 原始大小写
	LegacyID             bool   // 是否由旧式 ID 算法生成
	Name                 string
	Author               string
	Description          string
	Authors              []string // 多作者列表（如有）
	AuthorsList          []string
	SupportedVersions    []string
	HasSupportedVersions bool
	Dependencies         []Dependency
	LoadAfter            []string
	LoadBefore           []string
	ForceLoadAfter       []string
	ForceLoadBefore      []string
	IncompatibleWith     []string
	// DescriptionTruncated 等展示处理由 UI 层决定。
}

// ParseAboutFile 读取并解析 About.xml 或 About.xml.disabled。
func ParseAboutFile(path string) (*About, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 About.xml 失败: %w", err)
	}
	about, err := ParseAbout(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return about, nil
}

// ParseAbout 解析 About.xml 内容。结构错误或无法生成旧式 packageId 时返回错误。
func ParseAbout(data []byte) (*About, error) {
	root, err := ParseXMLTree(data)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(root.Name, "ModMetaData") {
		return nil, fmt.Errorf("根元素不是 ModMetaData，而是 %s", root.Name)
	}
	a := &About{}
	a.RawPackageID = textOf(root, "packageId")
	if strings.TrimSpace(a.RawPackageID) != "" {
		a.RawPackageID = strings.TrimSpace(a.RawPackageID)
		a.PackageID = strings.ToLower(a.RawPackageID)
	} else {
		// 缺失或为空：尝试旧式 ID 算法。
		authorNode := root.Child("author")
		nameNode := root.Child("name")
		descNode := root.Child("description")
		author := ""
		name := ""
		if authorNode != nil {
			author = authorNode.RawText()
		}
		if nameNode != nil {
			name = nameNode.RawText()
		}
		var descPtr *string
		if descNode != nil && !descNode.IsNull() {
			desc := descNode.RawText()
			descPtr = &desc
		}
		id, ok := LegacyPackageID(author, name, descPtr)
		if !ok {
			return nil, errors.New("缺少 packageId 且无法生成旧式 ID（缺少 author 或 name）")
		}
		a.RawPackageID = id
		a.PackageID = strings.ToLower(id)
		a.LegacyID = true
	}
	a.Name = strings.TrimSpace(textOf(root, "name"))
	a.Author = strings.TrimSpace(textOf(root, "author"))
	if authors := root.Child("authors"); authors != nil {
		a.Authors = listItems(authors)
	}
	a.Description = rawTextOf(root, "description")

	if sv := root.Child("supportedVersions"); sv != nil {
		a.HasSupportedVersions = true
		a.SupportedVersions = listItems(sv)
	} else {
		a.SupportedVersions = nil
	}

	if deps := effectiveNode(root, "modDependencies", "modDependenciesByVersion"); deps != nil {
		for _, li := range deps.ChildrenNamed("li") {
			pid := normalizePackageID(textOf(li, "packageId"))
			if pid == "" {
				continue
			}
			dep := Dependency{PackageID: pid, DisplayName: strings.TrimSpace(textOf(li, "displayName"))}
			if alts := li.Child("alternativePackageIds"); alts != nil {
				for _, alt := range listItems(alts) {
					n := normalizePackageID(alt)
					if n != "" && n != pid {
						dep.AlternativeIDs = append(dep.AlternativeIDs, n)
					}
				}
			}
			a.Dependencies = append(a.Dependencies, dep)
		}
	}

	if n := effectiveNode(root, "loadAfter", "loadAfterByVersion"); n != nil {
		a.LoadAfter = normalizeIDList(listItems(n))
	}
	if n := effectiveNode(root, "loadBefore", "loadBeforeByVersion"); n != nil {
		a.LoadBefore = normalizeIDList(listItems(n))
	}
	if n := effectiveNode(root, "incompatibleWith", "incompatibleWithByVersion"); n != nil {
		a.IncompatibleWith = normalizeIDList(listItems(n))
	}
	// forceLoad* 始终叠加，不受版本块影响。
	a.ForceLoadAfter = normalizeIDList(listItems(root.Child("forceLoadAfter")))
	a.ForceLoadBefore = normalizeIDList(listItems(root.Child("forceLoadBefore")))

	return a, nil
}

// effectiveNode 处理按版本替换：若 *ByVersion 中存在命中 1.7 的块，
// 用该块整体替换基础块（空块等同清空）；否则返回基础块。
func effectiveNode(root *XMLNode, baseName, byVersionName string) *XMLNode {
	if byVersion := root.Child(byVersionName); byVersion != nil {
		for _, block := range byVersion.Children {
			if block.Kind == ElementNode && isVersionKey17(block.Name) {
				return block
			}
		}
	}
	return root.Child(baseName)
}

// isVersionKey17 判断版本块键是否针对 1.7 生效：1.7、v1.7、v1.7.x 等。
func isVersionKey17(key string) bool {
	k := strings.TrimSpace(key)
	if len(k) > 0 && (k[0] == 'v' || k[0] == 'V') {
		k = k[1:]
	}
	return k == "1.7" || strings.HasPrefix(k, "1.7.")
}

func normalizePackageID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.ToLower(s)
}

func normalizeIDList(items []string) []string {
	var out []string
	for _, item := range items {
		if n := normalizePackageID(item); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func textOf(n *XMLNode, name string) string {
	c := n.Child(name)
	if c == nil {
		return ""
	}
	return c.RawText()
}

func rawTextOf(n *XMLNode, name string) string {
	c := n.Child(name)
	if c == nil {
		return ""
	}
	if c.IsNull() {
		return ""
	}
	return c.RawText()
}
