package assets

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func read(t *testing.T, name string) string {
	t.Helper()
	body, err := FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// 接口契约：本包只暴露一个 embed.FS，且只有这四个文件。
func TestPackageExposesOnlyTheEmbeddedFiles(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var exported []string
	for _, e := range entries {
		if info, _ := e.Info(); info.Size() > 1<<20 {
			t.Errorf("%s 有 %d 字节：仓内只存压缩后的 Mermaid", e.Name(), info.Size())
		}
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				exported = append(exported, "func "+n.Name.Name)
			case *ast.TypeSpec:
				exported = append(exported, "type "+n.Name.Name)
			case *ast.ValueSpec:
				for _, name := range n.Names {
					exported = append(exported, name.Name)
				}
			}
			return true
		})
	}
	if !slices.Equal(exported, []string{"FS"}) {
		t.Errorf("本包只应声明 FS，实际有 %v", exported)
	}

	var files []string
	embedded, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range embedded {
		files = append(files, e.Name())
	}
	if want := []string{"app.js", "mermaid.LICENSE", "mermaid.min.js.gz", "style.css"}; !slices.Equal(files, want) {
		t.Errorf("内嵌文件 = %v，应为 %v", files, want)
	}
	for _, want := range []string{"The MIT License (MIT)", "Knut Sveidqvist", "The above copyright notice and this permission notice shall be included"} {
		if !strings.Contains(read(t, "mermaid.LICENSE"), want) {
			t.Errorf("mermaid.LICENSE 缺少 %q", want)
		}
	}
}

// 样式与脚本不得引用任何站外或额外资源、不得把文字当 HTML 写入，也不得残留样稿专用代码。
var forbidden = regexp.MustCompile(`(?i)https?:|["'(\s]//[a-z0-9]|url\(|@import|\bimport\b|\bfetch\b|XMLHttpRequest|WebSocket|sendBeacon|innerHTML|outerHTML|insertAdjacentHTML|document\s*\.\s*write|\beval\b|new\s+Function|\.proto\b|data-proto|protoMissing|样稿`)

// chartSink 是唯一允许写入 HTML 的地方：图表组件在 strict 模式下产出的 SVG。
const chartSink = "c.view.innerHTML = r.svg;"

func violations(body string) []string {
	return forbidden.FindAllString(strings.Replace(body, chartSink, "", 1), -1)
}

func TestStyleAndScriptAreSelfContained(t *testing.T) {
	for _, name := range []string{"style.css", "app.js"} {
		body := read(t, name)
		if len(body) < 1000 {
			t.Errorf("%s 只有 %d 字节", name, len(body))
		}
		if bad := violations(body); bad != nil {
			t.Errorf("%s 出现 %q", name, bad)
		}
	}
	script := read(t, "app.js")
	if !strings.Contains(script, chartSink) {
		t.Errorf("脚本里没有 %q，白名单已失效", chartSink)
	}
	for _, bad := range []string{
		`src: url(https://cdn.example/a.woff)`, `@import "x.css";`, `s.src = "//cdn.example/x.js"`, `.proto { }`, `el.dataset.protoMissing`,
		`fetch('x')`, `fetch ('x')`, "fetch\n('x')", `window['fetch']('x')`,
		`box.innerHTML = now.error`, `box.innerHTML = raw.textContent`, `box.innerHTML = result.error`, "box\n  .innerHTML\n  =\n  r.textContent", `box['innerHTML'] = r.svg`,
		`c.view.innerHTML = r.svg + r.error;`, `c.view.innerHTML += r.svg;`, chartSink, // 白名单只抵一处
		`box.outerHTML = r.svg`, `box.insertAdjacentHTML('beforeend', r.svg)`, `document.write(r.svg)`,
	} {
		if violations(script+"\n"+bad) == nil {
			t.Errorf("守卫漏掉了 %q", bad)
		}
	}
}
