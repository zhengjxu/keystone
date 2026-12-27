package render

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"

	"context-infra/internal/model"
)

type targetKind int

const (
	toPage     targetKind = iota // 站内页面或本页锚点
	toImage                      // 随站提供的仓内图片
	toExternal                   // 外部网址或邮箱，新标签打开
	toPath                       // 站内没有对应页面的仓内路径：目录、源码、.html 原型、缺失文件
	toDenied                     // 越出仓库或协议不受支持
)

// target 是链接目标的分流结果；toPath 时 href 为仓内相对路径。
type target struct {
	kind targetKind
	href string
}

var (
	schemeRe  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*):`)
	imageExts = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"}
)

func (a *article) resolve(dest string) target {
	if m := schemeRe.FindStringSubmatch(dest); m != nil {
		if slices.Contains([]string{"http", "https", "mailto"}, strings.ToLower(m[1])) {
			return target{toExternal, dest}
		}
		return target{kind: toDenied}
	}
	name, fragment, _ := strings.Cut(dest, "#")
	name, _, _ = strings.Cut(name, "?")
	name, fragment = decode(name), decode(fragment)
	if name == "" {
		if a.excerpt {
			return target{toPage, relative(a.page, route(a.doc.Path), fragment)}
		}
		return target{toPage, relative("", "", fragment)}
	}
	absolute := strings.HasPrefix(name, "/") // 与 GitHub 一致，以仓库根为起点
	if absolute {
		name = path.Clean(strings.TrimLeft(name, "/"))
	} else {
		name = path.Join(path.Dir(a.doc.Path), name)
	}
	if a.site.Doc(name) != nil {
		return target{toPage, relative(a.page, route(name), fragment)}
	}
	image := slices.Contains(imageExts, strings.ToLower(path.Ext(name)))
	info, err := a.root.Stat(name)
	switch {
	case model.Outside(a.root, err) || absolute && model.Missing(err): // 仓内没有的绝对路径多半指向本机其他位置
		return target{kind: toDenied}
	case image && err != nil && !model.Missing(err):
		a.fail("读取图片", name, err)
	case image && err == nil && info.Mode().IsRegular() && a.provide(name):
		return target{toImage, relative(a.page, name, "")}
	}
	return target{toPath, name}
}

// provide 把被引用的图片收进产物；内容其实不是图片时返回 false。
func (b *builder) provide(name string) bool {
	if _, done := b.images[name]; done {
		return true
	}
	data, err := fs.ReadFile(b.root.FS(), name)
	if err != nil { // 存在却读不出来，不能发布缺图的站点
		b.fail("读取图片", name, err)
		return false
	}
	if svg := strings.EqualFold(path.Ext(name), ".svg"); svg && !isSVG(data) || !svg && !isRaster(data) {
		return false
	}
	b.images[name] = data
	return true
}

// isRaster 按文件头识别 PNG、JPEG、GIF 与 WebP。
func isRaster(data []byte) bool {
	for _, magic := range []string{"\x89PNG\r\n\x1a\n", "\xff\xd8\xff", "GIF87a", "GIF89a"} {
		if bytes.HasPrefix(data, []byte(magic)) {
			return true
		}
	}
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

// isSVG 要求整个文件是一份完整的 XML，且唯一的根元素是 svg，其外只有声明与注释。
func isSVG(data []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	depth, roots := 0, 0
	for {
		token, err := dec.Token() // 标签不配对或未闭合时也会报错
		if err != nil {
			return err == io.EOF && roots == 1
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if t.Name.Local != "svg" {
					return false
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return false
			}
		}
	}
}

func decode(s string) string {
	if d, err := url.PathUnescape(s); err == nil {
		return d
	}
	return s
}

// relative 返回从 page 指向 to 的相对地址。总是先回到站点根，因此在根路径、子路径与 file:// 下都成立。
func relative(page, to, fragment string) string {
	u := url.URL{Path: strings.Repeat("../", strings.Count(page, "/")) + to, Fragment: fragment}
	return u.String()
}

// tags 返回包裹链接文字的起止标签。
func (t target) tags(title string) (open, close string) {
	attr := ""
	if title != "" {
		attr = fmt.Sprintf(` title="%s"`, esc(title))
	}
	switch t.kind {
	case toExternal:
		return fmt.Sprintf(`<a href="%s" target="_blank" rel="noreferrer"%s>`, esc(t.href), attr), "</a>"
	case toPath:
		p := esc(t.href)
		return fmt.Sprintf(`<button type="button" class="path-chip" data-copy="%s" title="%s（点击复制路径）">`, p, p), string(icon("copy")) + "</button>"
	case toDenied:
		return `<span class="path-denied" title="链接指向仓库之外或协议不受支持，已停用">`, "</span>"
	}
	return fmt.Sprintf(`<a href="%s"%s>`, esc(t.href), attr), "</a>"
}

func (a *article) link(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	t := a.resolve(model.Unescape(n.Destination))
	open, end := t.tags(model.Unescape(n.Title))
	switch {
	case !entering:
		w.WriteString(end)
	case t.kind == toPath: // 按钮里只放文字；跳过子节点后仍会以 entering=false 回调一次
		w.WriteString(open + esc(model.PlainText(n, source)))
		return ast.WalkSkipChildren, nil
	default:
		w.WriteString(open)
	}
	return ast.WalkContinue, nil
}

func (a *article) autoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.AutoLink)
	if entering {
		dest := string(n.URL(source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(dest), "mailto:") {
			dest = "mailto:" + dest
		}
		open, end := a.resolve(dest).tags("")
		w.WriteString(open + esc(string(n.Label(source))) + end)
	}
	return ast.WalkContinue, nil
}

// image 只为仓内图片输出 <img>；外网图片与其余目标降级为链接文字，链接内的只留文字以免嵌套。
func (a *article) image(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	dest, alt, title := model.Unescape(n.Destination), model.PlainText(n, source), model.Unescape(n.Title)
	t := a.resolve(dest)
	if t.kind == toImage {
		fmt.Fprintf(w, `<img src="%s" alt="%s" loading="lazy"`, esc(t.href), esc(alt))
		if title != "" {
			fmt.Fprintf(w, ` title="%s"`, esc(title))
		}
		w.WriteString(">")
		return ast.WalkSkipChildren, nil
	}
	if alt == "" {
		alt = dest
		a.shown[n] = dest
	}
	open, end := t.tags(title)
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == ast.KindLink {
			open, end = "", ""
		}
	}
	w.WriteString(open + esc(alt) + end)
	return ast.WalkSkipChildren, nil
}
