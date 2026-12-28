package rimworld

import (
	"bytes"
	"encoding/xml"
)

// DefaultHeader 是写出 ModsConfig.xml 时统一使用的 XML 声明。
const DefaultHeader = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"

// SerializeXML 把 XML 树写成 4 空格缩进的可读文本（UTF-8 无 BOM），
// 可选是否在最前面加上 XML 声明。未知元素、属性和注释都会保留。
func SerializeXML(root *XMLNode, header bool) []byte {
	var b bytes.Buffer
	if header {
		b.WriteString(DefaultHeader)
	}
	writeNode(&b, root, 0)
	if b.Len() > 0 && b.Bytes()[b.Len()-1] != '\n' {
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func writeIndent(b *bytes.Buffer, depth int) {
	for i := 0; i < depth; i++ {
		b.WriteString("    ")
	}
}

func writeEscapedText(b *bytes.Buffer, s string) {
	_ = xml.EscapeText(b, []byte(s))
}

func writeNode(b *bytes.Buffer, n *XMLNode, depth int) {
	switch n.Kind {
	case CommentNode:
		writeIndent(b, depth)
		b.WriteString("<!--")
		b.WriteString(n.Comment)
		b.WriteString("-->\n")
		return
	case ProcInstNode:
		return
	}
	hasElementChildren := false
	for _, c := range n.Children {
		if c.Kind == ElementNode || c.Kind == CommentNode {
			hasElementChildren = true
			break
		}
	}
	writeIndent(b, depth)
	b.WriteByte('<')
	b.WriteString(n.Name)
	for _, a := range n.Attrs {
		b.WriteByte(' ')
		b.WriteString(a.Name.Local)
		b.WriteString("=\"")
		writeEscapedText(b, a.Value)
		b.WriteByte('"')
	}
	b.WriteByte('>')
	if !hasElementChildren {
		text := n.Text.String()
		if text != "" {
			writeEscapedText(b, text)
		}
		b.WriteString("</")
		b.WriteString(n.Name)
		b.WriteString(">\n")
		return
	}
	b.WriteByte('\n')
	// 有元素子节点时，绕过空白缩进文本，保留非空白文本（如果有）也已按规整输出。
	for _, c := range n.Children {
		writeNode(b, c, depth+1)
	}
	writeIndent(b, depth)
	b.WriteString("</")
	b.WriteString(n.Name)
	b.WriteString(">\n")
}

// cloneNode 深拷贝节点，用于写回时不修改解析得到的原始树。
func cloneNode(n *XMLNode) *XMLNode {
	if n == nil {
		return nil
	}
	c := &XMLNode{
		Kind:     n.Kind,
		Name:     n.Name,
		Attrs:    append([]xml.Attr(nil), n.Attrs...),
		Comment:  n.Comment,
		ProcInst: n.ProcInst,
	}
	c.Text.WriteString(n.Text.String())
	if len(n.Children) > 0 {
		c.Children = make([]*XMLNode, len(n.Children))
		for i, ch := range n.Children {
			c.Children[i] = cloneNode(ch)
		}
	}
	return c
}

// escapeGoString 辅助：把名字转成调试字符串。
