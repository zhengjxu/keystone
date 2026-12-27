package render

import (
	"encoding/json"
	"strings"

	"github.com/yuin/goldmark/ast"

	"context-infra/internal/model"
)

// indexPath 是检索索引：一段给全局变量赋值的普通脚本，file:// 下也能加载。
const indexPath = assetDir + "search-index.js"

// indexed 是索引中的一篇文档。各篇按 TREE.md 次序排列，先后即权重。
type indexed struct {
	Page  string  `json:"page"` // 相对站点根的地址，已编码
	Path  string  `json:"path"`
	Title string  `json:"title"`
	Tab   string  `json:"tab"` // 栏目短名
	Cold  bool    `json:"cold,omitempty"`
	Parts []*part `json:"parts"` // 首段在前，其后每个 H2、H3 各一段
}

// part 是文档的一段正文；首段没有标题与锚点。
type part struct {
	Heading string `json:"heading,omitempty"`
	Anchor  string `json:"anchor,omitempty"` // 标题的 id，未编码
	Text    string `json:"text,omitempty"`

	blocks []string // Text 的各块
}

// collect 在渲染之后按次序收集 n 之下各块的文字；有锚点的 H2、H3 各起一段，引用与列表里的也算。
// 与文档标题相同的一级标题已单独收录，不再重复。
func (a *article) collect(n ast.Node, source []byte) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if first := c.FirstChild(); first != nil && first.Type() == ast.TypeBlock {
			a.collect(c, source)
			continue
		}
		text := squeeze(model.ShownText(c, source, a.shown))
		if anchor, ok := a.anchors[c]; ok {
			a.parts = append(a.parts, &part{Heading: text, Anchor: anchor})
		} else if h, ok := c.(*ast.Heading); !ok || h.Level > 1 || text != squeeze(a.doc.Title) {
			last := a.parts[len(a.parts)-1]
			last.blocks = append(last.blocks, text)
		}
	}
}

// squeeze 把连续空白并成一个空格。
func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

// index 收录一篇渲染完的文档。
func (a *article) index() {
	for _, p := range a.parts {
		p.Text = squeeze(strings.Join(p.blocks, " "))
	}
	d := a.doc
	a.indexed = append(a.indexed, indexed{relative("", route(d.Path), ""), d.Path, squeeze(d.Title), sections[d.Section].name, d.Cold, a.parts})
}

// searchIndex 输出索引脚本。json 会转义 <、>、& 与 U+2028/2029，内容不可能提前结束脚本。
func (b *builder) searchIndex() []byte {
	data, err := json.Marshal(b.indexed)
	if err != nil {
		panic(err) // 只含字符串与布尔值
	}
	return []byte("window.ciIndex = " + string(data) + ";\n")
}
