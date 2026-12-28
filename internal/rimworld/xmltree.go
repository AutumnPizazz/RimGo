// Package rimworld 是领域层：模组模型、About.xml / ModsConfig.xml / LoadFolders.xml 解析。
// 只依赖 Go 标准库，不依赖 HTTP 或 UI 概念。
package rimworld

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// NodeKind 表示 XML 树节点的类型。
type NodeKind int

const (
	ElementNode NodeKind = iota
	CommentNode
	ProcInstNode
)

// XMLNode 是一棵保留元素、属性和文本顺序的最小 XML 树。
type XMLNode struct {
	Kind     NodeKind
	Name     string
	Attrs    []xml.Attr
	Children []*XMLNode
	Text     strings.Builder
	Comment  string
	ProcInst xml.ProcInst
}

// ParseXMLTree 解析带 BOM、XML 声明和任意缩进的 XML 文档，返回根元素。
func ParseXMLTree(data []byte) (*XMLNode, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	data = bytes.TrimPrefix(data, []byte{0xFE, 0xFF})
	data = bytes.TrimPrefix(data, []byte{0xFF, 0xFE})
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*XMLNode
	var root *XMLNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("XML 解析失败: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &XMLNode{Kind: ElementNode, Name: t.Name.Local, Attrs: append([]xml.Attr(nil), t.Attr...)}
			if len(stack) == 0 {
				if root != nil {
					return nil, errors.New("XML 解析失败: 存在多个根元素")
				}
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("XML 解析失败: 多余的结束标签")
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text.Write(t)
			} else if strings.TrimSpace(string(t)) != "" {
				return nil, errors.New("XML 解析失败: 根元素外存在文本")
			}
		case xml.Comment:
			if len(stack) > 0 {
				stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, &XMLNode{Kind: CommentNode, Comment: string(t)})
			}
		case xml.ProcInst:
			// XML 声明和其他处理指令不留在树里，写出时统一生成声明。
		}
	}
	if root == nil {
		return nil, errors.New("XML 解析失败: 缺少根元素")
	}
	return root, nil
}

// Attr 返回指定属性值（大小写不敏感匹配属性名）。
func (n *XMLNode) Attr(name string) (string, bool) {
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value, true
		}
	}
	return "", false
}

// Child 返回第一个指定名称的子元素（大小写不敏感）。
func (n *XMLNode) Child(name string) *XMLNode {
	for _, c := range n.Children {
		if c.Kind == ElementNode && strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

// ChildrenNamed 返回所有指定名称的子元素（大小写不敏感）。
func (n *XMLNode) ChildrenNamed(name string) []*XMLNode {
	var out []*XMLNode
	for _, c := range n.Children {
		if c.Kind == ElementNode && strings.EqualFold(c.Name, name) {
			out = append(out, c)
		}
	}
	return out
}

// RawText 返回节点自身的全部字符数据（未裁剪）。
func (n *XMLNode) RawText() string { return n.Text.String() }

// TrimmedText 返回裁剪空白后的文本。
func (n *XMLNode) TrimmedText() string { return strings.TrimSpace(n.Text.String()) }

// IsNull 判断 RimWorld 的 IsNull 属性。
func (n *XMLNode) IsNull() bool {
	v, ok := n.Attr("IsNull")
	return ok && strings.EqualFold(strings.TrimSpace(v), "true")
}

// listItems 读取形如 <tag><li>a</li><li>b</li></tag> 的列表，返回裁剪后的非空文本。
func listItems(n *XMLNode) []string {
	if n == nil {
		return nil
	}
	var out []string
	for _, li := range n.ChildrenNamed("li") {
		v := li.TrimmedText()
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
