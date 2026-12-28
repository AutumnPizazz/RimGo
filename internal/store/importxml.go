package store

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// importNode 是导入用的最小 XML 树，避免 store 依赖领域层写回能力。
type importNode struct {
	name     string
	text     strings.Builder
	children []*importNode
}

func (n *importNode) childText(name string) string {
	for _, c := range n.children {
		if strings.EqualFold(c.name, name) {
			return strings.TrimSpace(c.text.String())
		}
	}
	return ""
}

func (n *importNode) listItems() []string {
	var out []string
	for _, c := range n.children {
		if strings.EqualFold(c.name, "li") {
			if v := strings.TrimSpace(c.text.String()); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

func (n *importNode) childList(name string) []string {
	for _, c := range n.children {
		if strings.EqualFold(c.name, name) {
			return c.listItems()
		}
	}
	return nil
}

func parseXMLForImport(s string) (*importNode, error) {
	dec := xml.NewDecoder(bytes.NewReader([]byte(s)))
	var stack []*importNode
	var root *importNode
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
			n := &importNode{name: t.Name.Local}
			if len(stack) == 0 {
				if root != nil {
					return nil, errors.New("XML 解析失败：存在多个根元素")
				}
				root = n
			} else {
				p := stack[len(stack)-1]
				p.children = append(p.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("XML 解析失败：缺少根元素")
	}
	return root, nil
}
