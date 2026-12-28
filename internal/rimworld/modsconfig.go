package rimworld

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"strings"
)

// ModsConfig 是 ModsConfig.xml 的解析结果。
// 原始 XML 树保存在 Root 中，写回时只替换 activeMods 节点，
// version、knownExpansions 及其他未知节点原样保留。
type ModsConfig struct {
	Root            *XMLNode
	Version         string
	ActiveMods      []string // 原始大小写，顺序即加载顺序
	KnownExpansions []string
	// ActiveModsPresent 表示原始文件中是否存在 activeMods 节点。
	ActiveModsPresent bool
	// MissingVersion/Known 记录原文件是否缺少这些节点（用于诊断，不用于写回补齐）。
	MissingVersion bool
	MissingKnown   bool
}

// ParseModsConfig 解析 ModsConfig.xml 内容。
func ParseModsConfig(data []byte) (*ModsConfig, error) {
	root, err := ParseXMLTree(data)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(root.Name, "ModsConfigData") {
		return nil, fmt.Errorf("根元素不是 ModsConfigData，而是 %s", root.Name)
	}
	mc := &ModsConfig{Root: root}
	if v := root.Child("version"); v != nil {
		mc.Version = v.TrimmedText()
	} else {
		mc.MissingVersion = true
	}
	if a := root.Child("activeMods"); a != nil {
		mc.ActiveModsPresent = true
		mc.ActiveMods = listItems(a)
	}
	if k := root.Child("knownExpansions"); k != nil {
		mc.KnownExpansions = listItems(k)
	} else {
		mc.MissingKnown = true
	}
	return mc, nil
}

// ReadModsConfig 读取并解析 ModsConfig.xml。
func ReadModsConfig(path string) (*ModsConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	mc, err := ParseModsConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return mc, nil
}

// RenderActive 生成只替换了 activeMods 内容的新 ModsConfig.xml 内容。
// 已有 ID 的原始大小写会被保留（忽略大小写匹配）；新 ID 按传入形式写出。
// 返回的字节为 UTF-8 无 BOM，4 空格缩进，带统一 XML 声明。
func (mc *ModsConfig) RenderActive(active []string) []byte {
	originalCase := map[string]string{}
	for _, id := range mc.ActiveMods {
		key := strings.ToLower(strings.TrimSpace(id))
		if key == "" {
			continue
		}
		if _, ok := originalCase[key]; !ok {
			originalCase[key] = strings.TrimSpace(id)
		}
	}
	normalized := make([]string, 0, len(active))
	for _, id := range active {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if orig, ok := originalCase[strings.ToLower(id)]; ok {
			normalized = append(normalized, orig)
		} else {
			normalized = append(normalized, id)
		}
	}
	root := cloneNode(mc.Root)
	if root == nil {
		root = newNode("ModsConfigData")
	}
	activeNode := root.Child("activeMods")
	if activeNode == nil {
		activeNode = &XMLNode{Kind: ElementNode, Name: "activeMods"}
		// 放在 version 之后、knownExpansions 之前，保持与游戏一致的结构。
		inserted := false
		for i, c := range root.Children {
			if c.Kind == ElementNode && strings.EqualFold(c.Name, "knownExpansions") {
				root.Children = append(root.Children, nil)
				copy(root.Children[i+1:], root.Children[i:])
				root.Children[i] = activeNode
				inserted = true
				break
			}
		}
		if !inserted {
			root.Children = append(root.Children, activeNode)
		}
	}
	// 保留 activeMods 中非 li 的子节点（如注释），替换 li 列表。
	kept := make([]*XMLNode, 0, len(activeNode.Children))
	for _, c := range activeNode.Children {
		if c.Kind == CommentNode {
			kept = append(kept, c)
		}
	}
	activeNode.Children = kept
	for _, id := range normalized {
		li := &XMLNode{Kind: ElementNode, Name: "li"}
		li.Text.WriteString(id)
		activeNode.Children = append(activeNode.Children, li)
	}
	activeNode.Text.Reset()
	return SerializeXML(root, true)
}

// NewModsConfig 在 ModsConfig.xml 不存在时构造一份新配置。
// version 取 Version.txt 内容，knownExpansions 取探测到的官方 DLC，activeMods 取当前列表。
func NewModsConfig(gameVersion string, active []string, knownExpansions []string) *ModsConfig {
	root := newNode("ModsConfigData")
	v := &XMLNode{Kind: ElementNode, Name: "version"}
	v.Text.WriteString(strings.TrimSpace(gameVersion))
	root.Children = append(root.Children, v)
	mc := &ModsConfig{Root: root, Version: strings.TrimSpace(gameVersion)}
	mc.ActiveMods = append([]string(nil), active...)
	mc.KnownExpansions = append([]string(nil), knownExpansions...)
	mc.ActiveModsPresent = true
	return mc
}

// RenderNew 写出包含 version、activeMods、knownExpansions 的完整新配置。
func (mc *ModsConfig) RenderNew(active []string, knownExpansions []string) []byte {
	root := newNode("ModsConfigData")
	v := &XMLNode{Kind: ElementNode, Name: "version"}
	v.Text.WriteString(strings.TrimSpace(mc.Version))
	known := &XMLNode{Kind: ElementNode, Name: "knownExpansions"}
	for _, id := range knownExpansions {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		li := &XMLNode{Kind: ElementNode, Name: "li"}
		li.Text.WriteString(id)
		known.Children = append(known.Children, li)
	}
	root.Children = append(root.Children, v, &XMLNode{Kind: ElementNode, Name: "activeMods"}, known)
	tmp := &ModsConfig{Root: root, Version: mc.Version, ActiveModsPresent: true}
	return tmp.RenderActive(active)
}

func newNode(name string) *XMLNode {
	return &XMLNode{Kind: ElementNode, Name: name}
}

// Validate 检查 ModsConfig 结构是否可用于写回（具有根元素）。
func (mc *ModsConfig) Validate() error {
	if mc == nil || mc.Root == nil {
		return errors.New("ModsConfig 为空")
	}
	if !strings.EqualFold(mc.Root.Name, "ModsConfigData") {
		return errors.New("根元素不是 ModsConfigData")
	}
	return nil
}

// ensure xml import used (attrs preserved via cloneNode)
var _ = xml.StartElement{}
