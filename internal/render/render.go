// Package render 把扫描结果渲染成整站产物：输出路径 → 字节。dev 与 build 共用同一份产物。
package render

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"context-infra/internal/assets"
	"context-infra/internal/model"
)

// Options 是产物的可选差异。
type Options struct {
	Dev bool // 预览页：放行同源连接并启用热更新
}

// Render 渲染整站。root 只用于核对链接目标与读取被引用的图片。
func Render(site *model.Site, root *os.Root, opts Options) (map[string][]byte, error) {
	b := &builder{site: site, root: root, dev: opts.Dev, images: map[string][]byte{}, indexed: []indexed{}, csp: csp,
		out: map[string][]byte{assetDir + "style.css": asset("style.css"), assetDir + "app.js": asset("app.js")}}
	if opts.Dev {
		b.csp += "; connect-src 'self'"
	}
	b.nav = b.navigation()
	for _, d := range site.Docs {
		b.document(d)
	}
	for _, t := range b.nav {
		if t.Section != model.Home && t.Section != model.Ideas {
			b.overview(t)
		}
	}
	b.home()
	b.out[indexPath] = b.searchIndex()
	maps.Copy(b.out, b.images)
	return b.out, b.err
}

const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'"

// assetDir 存放框架自带的资产，与仓库内容分开。
const assetDir = "_ci/"

// asset 返回内嵌资产的一份副本。
func asset(name string) []byte {
	body, err := assets.FS.ReadFile(name)
	if err != nil {
		panic(err) // 内嵌数据在编译时就已确定
	}
	return body
}

// mermaid 是解压后的图表组件，约 3.5 MB，首次用到时才解压。
var mermaid = sync.OnceValue(func() string {
	var js strings.Builder
	r, err := gzip.NewReader(bytes.NewReader(asset("mermaid.min.js.gz")))
	if err == nil {
		_, err = io.Copy(&js, r)
	}
	if err != nil {
		panic(err)
	}
	return js.String()
})

// sections 是各栏目的短名与一句话说明。
var sections = map[model.Section]struct{ name, about string }{
	model.Home:  {"驾驶舱", ""},
	model.Core:  {"宪章", "项目的使命、边界与协作规则，每次会话必读"},
	model.Ideas: {"想法", "只回答做不做，终态由人拍板"},
	model.Tasks: {"任务", "正在推进的任务单与验收进展"},
	model.Specs: {"规格", "现行功能规格与验收标准"},
	model.Arch:  {"架构", "系统结构、模块边界与接口契约"},
	model.ADR:   {"决策", "关键技术取舍与理由，只追加不改写"},
	model.Ops:   {"运维", "构建、验证与发布的操作手册"},
	model.Cold:  {"归档", "调研与已结束的文档，仅供回溯"},
}

const (
	progressPath = "docs/PROGRESS.md"
	readmePath   = "README.md"
	adrIndexPath = "docs/adr/README.md"
)

// route 是文档详情页的输出路径。
func route(doc string) string { return strings.TrimSuffix(doc, ".md") + ".html" }

// tabRoute 是栏目入口的输出路径。
func tabRoute(s model.Section) string {
	switch s {
	case model.Home:
		return "index.html"
	case model.Ideas:
		return route("docs/IDEAS.md")
	}
	return string(s) + ".html"
}

type builder struct {
	site   *model.Site
	root   *os.Root
	csp    string
	dev    bool
	nav    []tab
	out    map[string][]byte // 生成的页面与框架资产
	images map[string][]byte // 已核对过内容的仓内图片；与页面分开存放，以免互相误认
	err    error             // 首个错误，非空时整站作废

	indexed    []indexed
	milestones string // PROGRESS 页中里程碑表格的锚点
}

func (b *builder) fail(what, name string, err error) {
	if b.err == nil {
		b.err = fmt.Errorf("%s %s 失败: %w", what, name, err)
	}
}

// 以下是模板数据。
type (
	page struct {
		CSP, Title   string
		Dev, Mermaid bool // 是否启用热更新；本页是否含图表
		Site         *model.Site
		Home, Assets string // 首页与资产目录的相对地址
		Tabs         []tab
		Section      model.Section
		Name         string // 当前栏目短名
		Side         [][]link
		TOC          []tocItem

		// 正文由以下部分按需组成
		Lead   *lead
		Tally  *tally
		Glance []card
		Rest   template.HTML
		Stages *stages
		Board  *board
		Sheet  *sheet
		Panels []panel
	}
	tab struct {
		Section    model.Section
		Name, Href string
		Count      int // 0 表示不显示数量
		Current    bool
	}
	link struct {
		Href, Text, Path string
		Icon             string // 为空时画状态圆点
		Tone             model.Tone
		Current          bool
	}
	tocItem struct {
		heading
		Href string
	}
	lead  struct{ Title, About, More string }
	tally struct {
		Total int
		Unit  string
		Pills []count
	}
	count struct {
		Label string
		Tone  model.Tone
		N     int
	}
	card struct {
		Kind, Title, Label string
		Need               string // yes / no，仅「等我介入」有值
		Icon               string
		Tone               model.Tone // 图标底片的颜色，为空时不垫底片
		Count              int
		Body               template.HTML
	}
	stages struct {
		Count  int
		More   string
		Groups []stageGroup
	}
	stageGroup struct {
		Name  string
		Tone  model.Tone
		Open  bool
		Items []stage
	}
	stage struct {
		Name string
		Note template.HTML
	}
	board struct {
		Cols         string // doc / adr
		Rows, Closed []row
		Empty        string
	}
	row struct {
		Href, Title string
		Doc         *model.Doc
		Status      model.Status
	}
	sheet struct {
		Doc    *model.Doc
		Status *model.Status // 想法收件箱已有计数条，不显示
		Cold   bool
		Body   template.HTML
	}
	panel struct {
		Section           model.Section
		Name, More, Empty string
		Count             int
		Rows              []row
	}
)

//go:embed page.tmpl
var pageSource string

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{"icon": icon}).Parse(pageSource))

// icon 引用页内图标，图形定义在 page.tmpl 末尾。
func icon(name any, class ...string) template.HTML {
	return template.HTML(fmt.Sprintf(`<svg class="%s" viewBox="0 0 24 24" aria-hidden="true"><use href="#i-:%s"/></svg>`, strings.Join(append([]string{"i"}, class...), " "), name))
}

// navigation 列出有内容的栏目；驾驶舱始终保留。
func (b *builder) navigation() []tab {
	var tabs []tab
	for _, s := range model.Sections {
		docs := b.site.In(s)
		t := tab{Section: s, Name: sections[s].name, Href: tabRoute(s), Count: len(docs)}
		switch {
		case s == model.Home || s == model.Ideas && len(docs) > 0:
			t.Count = 0
		case len(docs) == 0 && !(s == model.ADR && b.site.Doc(adrIndexPath) != nil):
			continue
		}
		tabs = append(tabs, t)
	}
	return tabs
}

// write 补齐公共框架并输出一页。
func (b *builder) write(name string, s model.Section, p page) {
	p.CSP, p.Dev, p.Site, p.Section, p.Name = b.csp, b.dev, b.site, s, sections[s].name
	p.Home, p.Assets = relative(name, "index.html", ""), relative(name, assetDir, "")
	if p.Mermaid && b.out[assetDir+"mermaid.min.js"] == nil { // 图表组件很大，用到才随站提供，且只备一份
		b.out[assetDir+"mermaid.min.js"], b.out[assetDir+"mermaid.LICENSE"] = []byte(mermaid()), asset("mermaid.LICENSE")
	}
	for _, t := range b.nav {
		t.Current, t.Href = t.Section == s, relative(name, t.Href, "")
		p.Tabs = append(p.Tabs, t)
	}
	p.Side = b.side(name, s)
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, p); err != nil {
		b.fail("渲染", name, err)
	}
	b.out[name] = buf.Bytes()
}

// side 是当前栏目的左栏目录，分组之间画分隔线。
func (b *builder) side(page string, s model.Section) [][]link {
	item := func(to, text, src, icon string, tone model.Tone) link {
		return link{relative(page, to, ""), text, src, icon, tone, to == page}
	}
	var docs []link
	for _, d := range b.site.In(s) {
		known, ok := map[string]struct{ text, icon string }{
			progressPath: {"完整进度", "activity"}, "docs/TREE.md": {"全仓索引", "grid"}, readmePath: {"项目简介", "specs"}, "docs/IDEAS.md": {"想法收件箱", "ideas"},
		}[d.Path]
		if !ok {
			known.text = d.Title
		}
		docs = append(docs, item(route(d.Path), known.text, d.Path, known.icon, d.StatusIn(s).Tone))
	}
	switch s {
	case model.Home:
		return [][]link{append([]link{item("index.html", "首页", "", "home", "")}, docs...)}
	case model.Ideas:
		return [][]link{docs}
	}
	groups := [][]link{{item(tabRoute(s), "总览", "", "grid", "")}, docs}
	if s == model.ADR && b.site.Doc(adrIndexPath) != nil {
		groups = append(groups, []link{item(route(adrIndexPath), "决策索引原文", adrIndexPath, "adr", "")})
	}
	return slices.DeleteFunc(groups, func(g []link) bool { return len(g) == 0 })
}

// document 输出一篇文档的详情页；想法收件箱兼作栏目入口，顶部加说明与计数。
func (b *builder) document(d *model.Doc) {
	name := route(d.Path)
	a := b.article(d, name)
	p := page{Title: d.Title, Sheet: b.sheet(a, d)}
	p.Mermaid = a.diagrams // 渲染正文之后才知道
	a.index()
	if d.Section == model.Ideas {
		p.Title = sections[model.Ideas].name
		p.Lead = &lead{Title: p.Title, About: sections[model.Ideas].about}
		p.Tally = newTally("条", b.site.IdeaStatuses())
	} else {
		p.TOC = a.toc()
	}
	if m := b.site.Cockpit.Milestones; m != nil && d.Path == progressPath {
		if i := slices.IndexFunc(a.outline, func(h heading) bool { return h.Level == 2 && h.Text == m.Heading }); i >= 0 {
			b.milestones = a.outline[i].ID
		}
	}
	b.write(name, d.Section, p)
}

func (b *builder) sheet(a *article, d *model.Doc) *sheet {
	s := &sheet{Doc: d, Cold: d.Cold, Body: a.render(d.Body)}
	if d.Section != model.Ideas {
		status := d.StatusIn(d.Section)
		s.Status = &status
	}
	return s
}

func (a *article) toc() []tocItem {
	var out []tocItem
	for _, h := range a.outline {
		out = append(out, tocItem{h, relative("", "", h.ID)})
	}
	return out
}

// overview 输出栏目总览页。
func (b *builder) overview(t tab) {
	s := t.Section
	brd := &board{Cols: "doc", Rows: b.rows(b.site.In(s), s, t.Href)}
	switch s {
	case model.ADR:
		brd.Cols, brd.Empty = "adr", emptyText[s]
	case model.Tasks:
		brd.Closed = b.rows(b.site.ClosedTasks(), model.Cold, t.Href)
	}
	var statuses []model.Status
	for _, r := range brd.Rows {
		statuses = append(statuses, r.Status)
	}
	b.write(t.Href, s, page{
		Title: t.Name,
		Lead:  &lead{Title: t.Name, About: sections[s].about},
		Tally: newTally("篇", statuses),
		Board: brd,
	})
}

var emptyText = map[model.Section]string{model.Tasks: "暂无活跃任务", model.Specs: "暂无现行规格", model.ADR: "暂无架构决策"}

var adrPrefixRe = regexp.MustCompile(`^ADR-\d{4}\s*[:：]?\s*`)

func (b *builder) rows(docs []*model.Doc, s model.Section, page string) []row {
	var out []row
	for _, d := range docs {
		r := row{Href: relative(page, route(d.Path), ""), Title: d.Title, Doc: d, Status: d.StatusIn(s)}
		if s == model.ADR && page == tabRoute(s) { // 总览表另有编号列
			if short := adrPrefixRe.ReplaceAllString(d.Title, ""); short != "" {
				r.Title = short
			}
		}
		out = append(out, r)
	}
	return out
}

// toneOrder 是按状态分组与计数的次序：先是要人处理的，最后是已结束的。
var toneOrder = []struct {
	tone model.Tone
	name string
}{
	{model.Attn, "需介入"}, {model.Progress, "进行中"}, {model.Wait, "待开始"},
	{model.None, "未标状态"}, {model.Done, "已完成"}, {model.Over, "已归档"},
}

// newTally 按状态计数；没有可数的条目时为 nil，不显示计数条。
func newTally(unit string, statuses []model.Status) *tally {
	if len(statuses) == 0 {
		return nil
	}
	t := &tally{Total: len(statuses), Unit: unit}
	for _, o := range toneOrder {
		for _, st := range statuses {
			if st.Tone != o.tone {
				continue
			}
			i := slices.IndexFunc(t.Pills, func(c count) bool { return c.Label == st.Label && c.Tone == st.Tone })
			if i < 0 {
				i = len(t.Pills)
				t.Pills = append(t.Pills, count{Label: st.Label, Tone: st.Tone})
			}
			t.Pills[i].N++
		}
	}
	return t
}

// home 输出首页：速览 → 整篇 PROGRESS → README，依次回退。
func (b *builder) home() {
	const name = "index.html"
	p := page{Title: sections[model.Home].name, Lead: &lead{Title: sections[model.Home].name}}
	progress, cockpit := b.site.Doc(progressPath), b.site.Cockpit
	a := b.article(progress, name)
	if progress != nil {
		p.Lead.More = relative(name, route(progressPath), "")
	}
	switch readme := b.site.Doc(readmePath); {
	case cockpit.Overview != nil:
		a.excerpt = true
		p.Lead.Title, p.Lead.About = "驾驶舱速览", cockpit.Overview.Note
		p.Glance = a.glance(cockpit.Overview)
		p.Rest = a.renderNode(cockpit.Overview.Rest, cockpit.Overview.Source)
		if cockpit.Milestones != nil {
			p.Stages = a.stages(cockpit.Milestones)
		}
	case progress != nil:
		p.Sheet = b.sheet(a, progress)
		p.TOC = a.toc()
	case readme != nil:
		a.doc = readme
		p.Sheet = b.sheet(a, readme)
		p.TOC = a.toc()
	}
	if progress != nil {
		p.Panels = []panel{
			b.panel(model.Tasks, "活跃任务"), b.panel(model.Specs, "现行规格"), b.panel(model.ADR, "最近决策"),
		}
	} else {
		for _, t := range b.nav[1:] {
			p.Panels = append(p.Panels, b.panel(t.Section, t.Name))
		}
	}
	p.Mermaid = a.diagrams
	b.write(name, model.Home, p)
}

// panel 是首页的栏目卡片，列出前三篇。
func (b *builder) panel(s model.Section, name string) panel {
	docs := b.site.In(s)
	if s == model.ADR {
		docs = b.site.Decisions()
	}
	p := panel{Section: s, Name: name, Count: len(docs), Empty: emptyText[s], Rows: b.rows(docs[:min(3, len(docs))], s, "index.html")}
	if len(docs) > 0 {
		p.More = tabRoute(s)
	}
	return p
}

// glance 按「等我介入、版本、正在进行、其余」排列速览卡片。
func (a *article) glance(o *model.Overview) []card {
	var out []card
	for _, it := range o.Items {
		title, _, _ := strings.Cut(it.Label, "（")
		c := card{Kind: it.Kind, Title: title, Label: it.Label, Body: inline(a.renderNode(it.Body, o.Source)), Icon: "link", Tone: model.None}
		switch {
		case it.NeedAction:
			c.Need, c.Count, c.Icon, c.Tone = "yes", a.steps, "hand", model.Attn
		case it.Kind == "need":
			c.Need, c.Icon, c.Tone = "no", "check", model.Done
		case it.Kind == "now":
			c.Icon, c.Tone = "activity", model.Progress
		case it.Kind == "version":
			c.Icon = "tag"
		case it.Kind == "links":
			c.Tone = ""
		}
		out = append(out, c)
	}
	order := []string{"now", "version", "need"} // 越靠后越优先，其余为 -1
	slices.SortStableFunc(out, func(x, y card) int { return slices.Index(order, y.Kind) - slices.Index(order, x.Kind) })
	return out
}

func (a *article) stages(m *model.Milestones) *stages {
	out := &stages{Count: len(m.Items), More: relative(a.page, route(progressPath), a.milestones)}
	for _, o := range toneOrder {
		g := stageGroup{Name: o.name, Tone: o.tone, Open: o.tone != model.Done && o.tone != model.Over}
		for _, it := range m.Items {
			if it.Status.Tone == o.tone {
				g.Items = append(g.Items, stage{it.Name, inline(a.render(it.Note))})
			}
		}
		if len(g.Items) > 0 {
			out.Groups = append(out.Groups, g)
		}
	}
	return out
}

// Hint 是左栏条目的悬停提示：完整标题与源路径。
func (l link) Hint() string { return strings.TrimSpace(l.Text + "\n" + l.Path) }
