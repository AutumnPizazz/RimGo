package rimworld

import (
	"fmt"
	"os"
	"strings"
)

// LoadFolderEntry 是 LoadFolders.xml 中某个版本块下的一条目录项。
type LoadFolderEntry struct {
	Path  string
	Attrs []XMLAttribute
}

// XMLAttribute 是保留顺序的简单属性键值。
type XMLAttribute struct {
	Name  string
	Value string
}

// LoadFolderBlock 是 LoadFolders.xml 中一个版本块（如 <v1.7>）。
type LoadFolderBlock struct {
	Version string
	Entries []LoadFolderEntry
}

// LoadFolders 是 LoadFolders.xml 的解析结果。
type LoadFolders struct {
	Blocks []LoadFolderBlock
}

// ParseLoadFoldersFile 读取 LoadFolders.xml。
func ParseLoadFoldersFile(path string) (*LoadFolders, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 LoadFolders.xml 失败: %w", err)
	}
	return ParseLoadFolders(data)
}

// ParseLoadFolders 解析 LoadFolders.xml。结构不规范时返回错误，由调用方决定忽略。
func ParseLoadFolders(data []byte) (*LoadFolders, error) {
	root, err := ParseXMLTree(data)
	if err != nil {
		return nil, err
	}
	lf := &LoadFolders{}
	for _, block := range root.Children {
		if block.Kind != ElementNode {
			continue
		}
		b := LoadFolderBlock{Version: block.Name}
		for _, li := range block.ChildrenNamed("li") {
			e := LoadFolderEntry{Path: normalizeLoadFolderPath(li.RawText())}
			for _, a := range li.Attrs {
				e.Attrs = append(e.Attrs, XMLAttribute{Name: a.Name.Local, Value: a.Value})
			}
			b.Entries = append(b.Entries, e)
		}
		lf.Blocks = append(lf.Blocks, b)
	}
	return lf, nil
}

func normalizeLoadFolderPath(raw string) string {
	p := strings.TrimSpace(raw)
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || p == "." || p == "./" || p == "/" {
		return ""
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	p = strings.Trim(p, "/")
	if p == "." {
		return ""
	}
	return p
}

// Has17Content 判断模组是否包含当前版本(1.7)相关内容：
// 没有 LoadFolders.xml 时视为包含；存在时要求有 1.7 版本块且其中至少有一条目录项。
// 返回值 valid 表示文件是否可解析，hasContent 表示是否包含 1.7 内容。
func (lf *LoadFolders) Has17Content() bool {
	if lf == nil {
		return true
	}
	for _, b := range lf.Blocks {
		if isVersionKey17(b.Version) && len(b.Entries) > 0 {
			return true
		}
	}
	return false
}

// Has17Block 判断是否存在 1.7 版本块（即使为空块）。
func (lf *LoadFolders) Has17Block() bool {
	if lf == nil {
		return false
	}
	for _, b := range lf.Blocks {
		if isVersionKey17(b.Version) {
			return true
		}
	}
	return false
}
