package scaffold

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// all 是空目录里应当生成的 15 项，spec 是其中基线 Spec 的文件名。
func all(spec string) []string {
	return []string{
		"AGENTS.md", "README.md", ".gitignore", "docs/CORE.md", "docs/PROGRESS.md", "docs/TREE.md", "docs/IDEAS.md", "docs/INTERFACE_CONTRACTS.md",
		"docs/ARCHITECTURE.md", "docs/adr/README.md", "docs/specs/README.md", "docs/specs/" + spec, "docs/runbook/acceptance.md", "CLAUDE.md", "GEMINI.md",
	}
}

// repo 新建一个叫 demo 的仓库，内容以 -> 开头的是软链，以 / 结尾的路径是目录。
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir += "/demo"
	mkdir := func(name string) {
		if err := os.MkdirAll(name, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mkdir(dir)
	for name, text := range files {
		file := dir + "/" + name
		if strings.HasSuffix(name, "/") {
			mkdir(file)
			continue
		}
		mkdir(filepath.Dir(file))
		if target, ok := strings.CutPrefix(text, "->"); ok {
			err = os.Symlink(target, file)
		} else {
			err = os.WriteFile(file, []byte(text), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func initialize(t *testing.T, dir string, opt Options) (Result, error) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	return Init(root, opt)
}

// snapshot 返回目录里每一项的内容；软链记作 ->目标，目录记作 /。
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	seen := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name, text := strings.TrimPrefix(p, dir+"/"), "/"
		if d.Type()&fs.ModeSymlink != 0 {
			text, err = os.Readlink(p)
			text = "->" + text
		} else if !d.IsDir() {
			var data []byte
			data, err = os.ReadFile(p)
			text = string(data)
		}
		seen[name] = text
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

func same(t *testing.T, what string, got Result, created, overwritten, skipped []string) {
	t.Helper()
	if !slices.Equal(got.Created, created) || !slices.Equal(got.Overwritten, overwritten) || !slices.Equal(got.Skipped, skipped) {
		t.Errorf("%s: 得到 %+v\n应为 创建 %q 覆盖 %q 跳过 %q", what, got, created, overwritten, skipped)
	}
}

func TestInitEmpty(t *testing.T) {
	long := strings.Repeat("长", 40)
	for name, spec := range map[string]string{"": "v0.1-demo-spec.md", long: "v0.1-" + long + "-spec.md"} {
		dir := repo(t, nil)
		r, err := initialize(t, dir, Options{Name: name, Date: "2026-01-02"})
		if err != nil {
			t.Fatal(err)
		}
		same(t, name, r, all(spec), nil, nil)
		got := snapshot(t, dir)
		for _, d := range []string{"docs", "docs/adr", "docs/specs", "docs/runbook"} {
			if got[d] != "/" {
				t.Errorf("缺少目录 %s", d)
			}
			delete(got, d)
		}
		if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, slices.Sorted(slices.Values(all(spec)))) {
			t.Errorf("磁盘上多了或少了: %q", names)
		}
		for file, text := range got {
			if !utf8.ValidString(text) || strings.HasPrefix(text, "\uFEFF") || strings.Contains(text, "{{") || strings.Contains(text, "冷启动渲染提示") || strings.Contains(text, "check-docs-and-layout") {
				t.Errorf("%s: 编码不对，或留有占位符、渲染提示注释、Python 脚本", file)
			}
			if file == "docs/PROGRESS.md" || file == "docs/INTERFACE_CONTRACTS.md" {
				for i, l := range strings.Split(text, "\n") {
					if len(l) > 600 {
						t.Errorf("%s:%d 有 %d 字节", file, i+1, len(l))
					}
				}
			}
		}
		if got["CLAUDE.md"] != "->AGENTS.md" || got["GEMINI.md"] != "->AGENTS.md" {
			t.Errorf("软链不对: %q %q", got["CLAUDE.md"], got["GEMINI.md"])
		}
		if !strings.Contains(got["docs/PROGRESS.md"], "| 2026-01-02 | Init |") || !strings.Contains(got["docs/PROGRESS.md"], "`v0.1`") {
			t.Error("看板里应有日期与版本")
		}
		// 索引里登记的正好是这 15 项（跳过 HTML 注释内的示例行，兼容单元格内多路径如 `CLAUDE.md` / `GEMINI.md`）
		cleanTree := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(got["docs/TREE.md"], "")
		var listed []string
		for _, m := range regexp.MustCompile(`(?m)^\|([^|\n]+)\|`).FindAllStringSubmatch(cleanTree, -1) {
			for _, tk := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(m[1], -1) {
				listed = append(listed, tk[1])
			}
		}
		if !slices.Equal(slices.Sorted(slices.Values(listed)), slices.Sorted(slices.Values(all(spec)))) {
			t.Errorf("索引登记了 %q", listed)
		}
	}
}

func TestOptions(t *testing.T) {
	bad := []Options{{Name: " "}, {Name: strings.Repeat("a", 121)}, {Name: "a\nb"}, {Name: "\ndemo"}, {Name: "demo\t"}, {Name: "demo\r"}, {Name: "demo\u2028"}, {Name: "\u2029demo"}, {Name: strings.Repeat(" ", 120) + "a"}, {Name: "a\x00"}, {Name: "a\u0085b"}, {Name: "a\u2028b"}, {Name: "a\xffb"}, {Date: "今天"}, {Date: "2026-13-01"}}
	for _, r := range "`|<>[]{}\\*#" {
		bad = append(bad, Options{Name: "a" + string(r)})
	}
	for _, v := range []string{"0.1", "v1", "v1.2.3.4", "v0.1-rc", " v0.1", "v0.1\n", "v０.１", "../v0.1", "v0." + strings.Repeat("1", 30)} {
		bad = append(bad, Options{Version: v})
	}
	dir := repo(t, nil)
	for _, opt := range bad {
		r, err := initialize(t, dir, opt)
		if !errors.Is(err, ErrOption) || len(snapshot(t, dir)) > 0 {
			t.Errorf("%+v: 应为参数有误且不写入，得到 %v", opt, err)
		}
		same(t, "参数有误", r, nil, nil, nil)
	}
	hash := filepath.Dir(dir) + "/a#b"
	if err := os.Mkdir(hash, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := initialize(t, hash, Options{}); !errors.Is(err, ErrOption) || !strings.Contains(err.Error(), "--name") {
		t.Errorf("目录名不能用作项目名时应提示 --name，得到 %v", err)
	}
	if _, err := initialize(t, hash, Options{Name: "ok"}); err != nil {
		t.Error(err)
	}
	for opt, spec := range map[Options]string{
		{Name: " My App "}: "v0.1-my-app-spec.md", {Name: "28.context_infra", Version: "v1.20.3"}: "v1.20.3-28-context-infra-spec.md",
		{Name: "--广告 & Ünï--"}: "v0.1-广告-ünï-spec.md", {Name: "!!!"}: "v0.1-project-spec.md", {Name: "../../x"}: "v0.1-x-spec.md",
		{Name: strings.Repeat("a", 120)}: "v0.1-" + strings.Repeat("a", 120) + "-spec.md",
	} {
		if r, err := initialize(t, repo(t, nil), opt); err != nil || !slices.Equal(r.Created, all(spec)) {
			t.Errorf("%+v: 应生成 %s，得到 %v %v", opt, spec, r.Created, err)
		}
	}
}

// 再次运行不改动任何东西；--force 只重写骨架文档，.gitignore、Spec 与软链仍保持原样。
func TestInitAgain(t *testing.T) {
	dir := repo(t, map[string]string{".gitignore": "我的规则\n", "docs/IDEAS.md": strings.Repeat("旧内容\n", 9999)})
	const spec = "v0.1-demo-spec.md"
	kept := func(name string) bool { return name == ".gitignore" || name == "docs/IDEAS.md" }
	r, err := initialize(t, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "首次", r, slices.DeleteFunc(all(spec), kept), nil, []string{".gitignore", "docs/IDEAS.md"})
	before := snapshot(t, dir)
	if r, err = initialize(t, dir, Options{Name: "other", Version: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	same(t, "再次", r, nil, nil, all(spec))
	if !maps.Equal(snapshot(t, dir), before) {
		t.Error("再次运行不该改动任何东西")
	}

	if r, err = initialize(t, dir, Options{Name: "other", Version: "v2.0", Force: true}); err != nil {
		t.Fatal(err)
	}
	safe := []string{".gitignore", "docs/specs/" + spec, "CLAUDE.md", "GEMINI.md"}
	same(t, "覆盖", r, nil, slices.DeleteFunc(all(spec), func(name string) bool { return slices.Contains(safe, name) }), safe)
	after := snapshot(t, dir)
	for _, name := range safe {
		if after[name] != before[name] {
			t.Errorf("--force 改动了 %s", name)
		}
	}
	fresh := repo(t, map[string]string{"docs/specs/" + spec: ""})
	if _, err := initialize(t, fresh, Options{Name: "other", Version: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	for name, text := range snapshot(t, fresh) {
		if !slices.Contains(safe, name) && after[name] != text {
			t.Errorf("%s 覆盖后应与新生成的一样", name)
		}
	}
}

// 已有 Spec 时不再生成基线，各文档的链接改指已有的那份。
func TestExistingSpec(t *testing.T) {
	for old, link := range map[string]string{"v0.1-demo-spec.md": "v0.1-demo-spec.md", "v1.0-old-spec.md": "v1.0-old-spec.md", "设计(二.md": "设计%28二.md"} {
		for _, force := range []bool{false, true} {
			dir := repo(t, map[string]string{"docs/specs/" + old: "原文", "docs/specs/a.txt": "", "docs/specs/b.md/": "", "docs/specs/RFC#1.md": "", "docs/specs/a.md": "->a.txt"})
			if old == "v0.1-demo-spec.md" { // 有同名的就用它，不管别的排得多前
				if err := os.WriteFile(dir+"/docs/specs/another.md", nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			r, err := initialize(t, dir, Options{Force: force})
			if err != nil {
				t.Fatal(err)
			}
			skipped := "docs/specs/" + old
			same(t, old, r, slices.DeleteFunc(all(old), func(name string) bool { return name == skipped }), nil, []string{skipped})
			got := snapshot(t, dir)
			if got[skipped] != "原文" || !strings.Contains(got["AGENTS.md"], "(docs/specs/"+link+")") || !strings.Contains(got["docs/runbook/acceptance.md"], "(../specs/"+link+")") || !strings.Contains(got["docs/TREE.md"], "`"+skipped+"`") {
				t.Errorf("%s: 应保持原样，并让链接指向它", old)
			}
		}
	}
}

// 有任何冲突就一次列全，且什么都不写；加 --force 也一样。
func TestConflicts(t *testing.T) {
	for _, c := range []struct {
		files map[string]string
		say   []string
	}{
		{map[string]string{"CLAUDE.md": "我写的", "GEMINI.md": "->README.md", "AGENTS.md/": "", "docs/TREE.md": "->x"},
			[]string{"有 4 处冲突，没有写入任何文件", "CLAUDE.md 是普通文件，加 --force 也不会覆盖", "GEMINI.md 是指向 README.md 的软链", "AGENTS.md 已存在，但不是普通文件", "docs/TREE.md 已存在，但不是普通文件"}},
		{map[string]string{"AGENTS.md": "->CLAUDE.md", "CLAUDE.md": "我写的", "GEMINI.md/": ""}, []string{"有 3 处冲突", "AGENTS.md 已存在，但不是普通文件", "GEMINI.md 已存在，但不是指向 AGENTS.md 的软链"}},
		{map[string]string{"docs": "文件"}, []string{"有 1 处冲突", "docs 已存在，但不是真正的目录"}},
		{map[string]string{"docs": "->real", "real/": ""}, []string{"有 1 处冲突", "docs 已存在，但不是真正的目录"}},
		{map[string]string{"docs/adr": "->../real", "docs/specs": "文件", "docs/runbook": "->no", "real/": ""}, []string{"有 3 处冲突", "docs/adr 已存在", "docs/specs 已存在", "docs/runbook 已存在"}},
		{map[string]string{"docs/specs/v0.1-demo-spec.md/": "", ".gitignore/": ""}, []string{"有 2 处冲突", "docs/specs/v0.1-demo-spec.md 已存在，但不是普通文件", ".gitignore 已存在"}},
		// 已有的 Spec 必须是能登记的普通文件；基线的位置上也不能是别的东西
		{map[string]string{"docs/specs/v0.1-demo-spec.md": "->missing.md"}, []string{"有 1 处冲突", "docs/specs/v0.1-demo-spec.md 已存在，但不是普通文件"}},
		{map[string]string{"docs/specs/v0.1-demo-spec.md": "->../real", "docs/real/": "", "docs/specs/old.md": ""}, []string{"有 1 处冲突", "docs/specs/v0.1-demo-spec.md 已存在，但不是普通文件"}},
		{map[string]string{"docs/specs/v0.1-demo-spec.MD": ""}, []string{"有 1 处冲突", "docs/specs/v0.1-demo-spec.MD 的文件名没法登记"}},
		{map[string]string{"docs/specs/old.md": "->../old.md", "docs/old.md": ""}, []string{"有 1 处冲突", "docs/specs/old.md 不是普通文件"}},
		{map[string]string{"docs/specs/design.MD": "", "docs/specs/RFC#1.md": "", "docs/specs/a b.md": "", "docs/specs/a`b.md": "", "docs/specs/<x>.md": "", "docs/specs/vX.Y-a.md": "", "docs/specs/NNNN.md": "", "docs/specs/a...md": ""},
			[]string{"有 8 处冲突", "docs/specs/design.MD 的文件名没法登记", "docs/specs/RFC#1.md 的文件名没法登记", "请改成以小写 .md 结尾"}},
	} {
		for _, force := range []bool{false, true} {
			dir := repo(t, c.files)
			before := snapshot(t, dir)
			r, err := initialize(t, dir, Options{Force: force})
			if err == nil || errors.Is(err, ErrOption) {
				t.Fatalf("%v: 应报冲突，得到 %v", c.files, err)
			}
			for _, say := range c.say {
				if !strings.Contains(err.Error(), say) {
					t.Errorf("应提到 %q，得到 %v", say, err)
				}
			}
			same(t, "冲突", r, nil, nil, nil)
			if !maps.Equal(snapshot(t, dir), before) {
				t.Errorf("%v: 有冲突却写入了", c.files)
			}
		}
	}
	if os.Getuid() == 0 {
		return
	}
	dir := repo(t, map[string]string{"docs/specs/x.txt": ""})
	for name, say := range map[string]string{"docs": "无法查看 docs/", "docs/specs": "无法查看 docs/specs/"} {
		if err := os.Chmod(dir+"/"+name, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := initialize(t, dir, Options{}); err == nil || !strings.Contains(err.Error(), "没有写入任何文件") || !strings.Contains(err.Error(), say) {
			t.Errorf("%s 打不开: 得到 %v", name, err)
		}
		os.Chmod(dir+"/"+name, 0o755)
	}
}

// 覆盖有硬链接的文件会改掉另一个名字下的内容，不论那个文件在不在仓库里。
func TestHardLinks(t *testing.T) {
	const spec = "docs/specs/v0.1-demo-spec.md"
	for _, pair := range [][2]string{{".gitignore", "README.md"}, {spec, "docs/CORE.md"}, {"../outside", "AGENTS.md"}, {"notes.txt", "docs/TREE.md"}, {"AGENTS.md", "README.md"}} {
		dir := repo(t, map[string]string{pair[0]: "原文", "docs/": ""})
		if err := os.Link(dir+"/"+pair[0], dir+"/"+pair[1]); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, filepath.Dir(dir))
		r, err := initialize(t, dir, Options{Force: true})
		if err == nil || !strings.Contains(err.Error(), pair[1]+" 与别的文件是硬链接") || !strings.Contains(err.Error(), "没有写入任何文件") {
			t.Errorf("%q: 得到 %v", pair, err)
		}
		same(t, pair[1], r, nil, nil, nil)
		if !maps.Equal(snapshot(t, filepath.Dir(dir)), before) {
			t.Errorf("%q: 内容被改动了", pair)
		}
		if _, err := initialize(t, dir, Options{}); err != nil || snapshot(t, dir)[pair[1]] != "原文" {
			t.Errorf("%q: 不覆盖时照常跳过，得到 %v", pair, err)
		}
	}
}

// 写入途中出错时停下，说明完成了哪些；预检之后被别人换掉的东西一概不碰。
func TestWriteFailures(t *testing.T) {
	real := writeAt
	t.Cleanup(func() { writeAt, closeFile = real, (*os.File).Close })
	broken := errors.New("磁盘满了")
	// on 让第 n 次写入先执行 f；f 返回错误时只写进一个字节。
	on := func(n int, f func() error) {
		calls := 0
		writeAt = func(file *os.File, text []byte, at int64) (int, error) {
			if calls++; calls >= n {
				if err := f(); err != nil {
					real(file, text[:1], at)
					return 1, err
				}
			}
			return real(file, text, at)
		}
	}
	once := func(f func()) func() error {
		done := false
		return func() error {
			if !done {
				done = true
				f()
			}
			return nil
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const spec = "v0.1-demo-spec.md"

	on(3, func() error { return broken })
	dir := repo(t, nil)
	r, err := initialize(t, dir, Options{})
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "写入 .gitignore 失败") || !strings.Contains(err.Error(), "可能不完整") {
		t.Errorf("得到 %v", err)
	}
	same(t, "新建失败", r, []string{"AGENTS.md", "README.md"}, nil, nil)
	if !slices.Equal(r.Incomplete, []string{".gitignore"}) {
		t.Errorf("新建失败: 不完整的有 %q", r.Incomplete)
	}

	old := map[string]string{"AGENTS.md": "甲", "README.md": "原来的内容"}
	failures := 0
	on(2, func() error { // 只有第二次失败，随后写回原文成功
		if failures++; failures == 1 {
			return broken
		}
		return nil
	})
	dir = repo(t, old)
	r, err = initialize(t, dir, Options{Force: true})
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "已写回原文") || snapshot(t, dir)["README.md"] != "原来的内容" {
		t.Errorf("得到 %v，README.md 是 %q", err, snapshot(t, dir)["README.md"])
	}
	same(t, "覆盖失败", r, nil, []string{"AGENTS.md"}, nil)
	if r.Incomplete != nil {
		t.Errorf("已写回原文，不算不完整: %q", r.Incomplete)
	}
	on(2, func() error { return broken })
	r, err = initialize(t, repo(t, old), Options{Force: true})
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "原文也没能写回") || !slices.Equal(r.Incomplete, []string{"README.md"}) {
		t.Errorf("得到 %v，不完整的有 %q", err, r.Incomplete)
	}

	// 关闭时才报错：写回的原文、刚写好的内容都不算数
	jammed := errors.New("关不上")
	closeFile = func(f *os.File) error { return errors.Join(f.Close(), jammed) }
	failures = 0
	on(1, func() error {
		if failures++; failures == 1 {
			return broken
		}
		return nil
	})
	r, err = initialize(t, repo(t, old), Options{Force: true})
	if !errors.Is(err, broken) || !errors.Is(err, jammed) || strings.Contains(err.Error(), "已写回原文") || !slices.Equal(r.Incomplete, []string{"AGENTS.md"}) {
		t.Errorf("得到 %v，不完整的有 %q", err, r.Incomplete)
	}
	writeAt = real
	r, err = initialize(t, repo(t, nil), Options{})
	if !errors.Is(err, jammed) || r.Created != nil || !slices.Equal(r.Incomplete, []string{"AGENTS.md"}) {
		t.Errorf("得到 %v，%+v", err, r)
	}
	closeFile = (*os.File).Close

	// 写第一个文件时，有人改动了后面要写的位置
	for name, c := range map[string]struct {
		change func(dir string)
		say    string
		intact map[string]string
	}{
		"冒出同名文件": {func(dir string) { must(os.WriteFile(dir+"/.gitignore", []byte("别人的"), 0o644)) }, "写入 .gitignore 失败", map[string]string{".gitignore": "别人的"}},
		"原文件被换掉": {func(dir string) {
			must(os.Rename(dir+"/README.md", dir+"/mine"))
			must(os.WriteFile(dir+"/README.md", []byte("别人的"), 0o644))
		}, "README.md 失败: 它在初始化期间被换掉了", map[string]string{"README.md": "别人的", "mine": "原来的内容"}},
		"原文件多了硬链接": {func(dir string) { must(os.Link(dir+"/README.md", dir+"/mine")) }, "README.md 失败: 它在初始化期间多了硬链接", map[string]string{"README.md": "原来的内容", "mine": "原来的内容"}},
		"原文件换成软链": {func(dir string) {
			must(os.Rename(dir+"/README.md", dir+"/mine"))
			must(os.WriteFile(dir+"/target", []byte("别人的"), 0o644))
			must(os.Symlink("target", dir+"/README.md"))
		}, "README.md 失败: 它在初始化期间被换掉了", map[string]string{"target": "别人的"}},
		"目录换成软链": {func(dir string) {
			must(os.Mkdir(dir+"/real", 0o755))
			must(os.Symlink("real", dir+"/docs"))
		}, "目录 docs 在初始化期间被换掉了", map[string]string{"real": "/", "real/CORE.md": ""}},
		"目录换成文件":  {func(dir string) { must(os.WriteFile(dir+"/docs", nil, 0o644)) }, "写入 docs/CORE.md 失败", nil},
		"冒出同名的软链": {func(dir string) { must(os.WriteFile(dir+"/CLAUDE.md", []byte("别人的"), 0o644)) }, "写入 CLAUDE.md 失败", map[string]string{"CLAUDE.md": "别人的"}},
		"仓库被换掉": {func(dir string) {
			must(os.Rename(dir, dir+"-moved"))
			must(os.Mkdir(dir, 0o755))
		}, "被换掉了，请核实", map[string]string{"CLAUDE.md": ""}},
	} {
		dir := repo(t, old)
		on(1, once(func() { c.change(dir) }))
		r, err := initialize(t, dir, Options{Force: true})
		if err == nil || !strings.Contains(err.Error(), c.say) || len(r.Overwritten) == 0 || r.Incomplete != nil {
			t.Errorf("%s: 应提到 %q，得到 %v，%+v", name, c.say, err, r)
		}
		got := snapshot(t, dir)
		for file, text := range c.intact {
			if got[file] != text {
				t.Errorf("%s: %s 是 %q，应为 %q", name, file, got[file], text)
			}
		}
	}

	writeAt = real
	dir = repo(t, nil)
	must(os.Chmod(dir, 0o555))
	defer os.Chmod(dir, 0o755)
	if r, err = initialize(t, dir, Options{}); os.Getuid() > 0 && !errors.Is(err, fs.ErrPermission) {
		t.Errorf("没有写权限应报错，得到 %+v %v", r, err)
	}
}
