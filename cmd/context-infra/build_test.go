package main

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"context-infra/internal/model"
	"context-infra/internal/render"
)

// runBuild 运行一次 build，返回退出码与全部输出。
func runBuild(repo, out string) (int, string) {
	var said strings.Builder
	code := run(context.Background(), []string{"build", "--repo", repo, "--out", out}, nil, &said, &said)
	return code, said.String()
}

func mkdir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func put(t *testing.T, file, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(file))
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, to, at string) string {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
	return at
}

// 会波及源仓库、或可能清掉别人文件的目录一律拒绝，且磁盘上什么都不变。
func TestBuildRefusesUnsafeOut(t *testing.T) {
	for name, c := range map[string]struct {
		say string
		set func(box, repo string) (from, out string) // 布置现场，返回 --repo 与 --out
	}{
		"仓库根":     {"它在源仓库里", func(_, repo string) (string, string) { return repo, repo }},
		"仓库根，带斜杠": {"它在源仓库里", func(_, repo string) (string, string) { return repo, repo + "/docs/../" }},
		"docs":    {"它在源仓库里", func(_, repo string) (string, string) { return repo, repo + "/docs" }},
		"仓内新目录":   {"它在源仓库里", func(_, repo string) (string, string) { return repo, repo + "/a/b/site" }},
		"仓内带标记的目录": {"它在源仓库里", func(_, repo string) (string, string) {
			put(t, repo+"/dist/"+marker, "")
			return repo, repo + "/dist"
		}},
		"--repo 是软链": {"它在源仓库里", func(box, repo string) (string, string) { return link(t, repo, box+"/alias"), repo + "/site" }},
		"经软链回到仓库":    {"它在源仓库里", func(box, repo string) (string, string) { return repo, link(t, repo, box+"/alias") + "/site" }},
		"经软链回到 docs": {"它在源仓库里", func(box, repo string) (string, string) {
			return repo, link(t, repo+"/docs", box+"/alias") + "/new/site"
		}},
		"大小写不同": {"它在源仓库里", func(_, repo string) (string, string) {
			upper := filepath.Join(filepath.Dir(repo), strings.ToUpper(filepath.Base(repo)))
			if _, err := os.Stat(upper); err != nil {
				return repo, repo // 磁盘区分大小写，这种写法指向别处
			}
			return repo, upper + "/site"
		}},
		"父目录": {"源仓库在它里面", func(box, repo string) (string, string) { return repo, box }},
		"父目录，带标记": {"源仓库在它里面", func(box, repo string) (string, string) {
			put(t, box+"/"+marker, "")
			return repo, box
		}},
		"父目录，--repo 是软链": {"源仓库在它里面", func(box, repo string) (string, string) {
			put(t, box+"/x/"+marker, "")
			if err := os.Rename(repo, box+"/x/repo"); err != nil {
				t.Fatal(err)
			}
			return link(t, box+"/x/repo", box+"/alias"), box + "/x"
		}},
		"系统根":    {"根目录", func(_, repo string) (string, string) { return repo, "/" }},
		"软链指向仓库": {"符号链接", func(box, repo string) (string, string) { return repo, link(t, repo, box+"/alias") }},
		"软链指向空目录": {"符号链接", func(box, repo string) (string, string) {
			return repo, link(t, mkdir(t, box+"/empty"), box+"/alias") + "/"
		}},
		"断掉的软链":  {"符号链接", func(box, repo string) (string, string) { return repo, link(t, box+"/none", box+"/alias") }},
		"上级软链断掉": {"no such file", func(box, repo string) (string, string) { return repo, link(t, box+"/none", box+"/alias") + "/site" }},
		"普通文件": {"它不是目录", func(box, repo string) (string, string) {
			put(t, box+"/file", "x")
			return repo, box + "/file"
		}},
		"上级是文件": {"not a directory", func(box, repo string) (string, string) {
			put(t, box+"/file", "x")
			return repo, box + "/file/site"
		}},
		"非空，无标记": {"没有 " + marker, func(box, repo string) (string, string) {
			put(t, box+"/mine/note.txt", "我的文件")
			return repo, box + "/mine"
		}},
		"标记在子目录": {"没有 " + marker, func(box, repo string) (string, string) {
			put(t, box+"/mine/sub/"+marker, "")
			return repo, box + "/mine"
		}},
		"标记是指向文件的软链": {"没有 " + marker, func(box, repo string) (string, string) {
			put(t, box+"/mine/note.txt", "我的文件")
			link(t, "note.txt", box+"/mine/"+marker)
			return repo, box + "/mine"
		}},
		"标记是断掉的软链": {"没有 " + marker, func(box, repo string) (string, string) {
			put(t, box+"/mine/note.txt", "我的文件")
			link(t, "none", box+"/mine/"+marker)
			return repo, box + "/mine"
		}},
		"标记的大小写不同": {"没有 " + marker, func(box, repo string) (string, string) { // 不区分大小写的磁盘上按名字也打得开
			put(t, box+"/mine/"+strings.ToUpper(marker), "")
			put(t, box+"/mine/locked/old.html", "旧")
			return repo, box + "/mine"
		}},
		"标记是目录": {"没有 " + marker, func(box, repo string) (string, string) {
			mkdir(t, box+"/mine/"+marker)
			return repo, box + "/mine"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			box := t.TempDir()
			put(t, box+"/repo/docs/a.md", "# 甲")
			from, out := c.set(box, box+"/repo")
			before := fingerprint(t, box)
			code, said := runBuild(from, out)
			if code != exitFailure || !strings.Contains(said, "拒绝导出到") || !strings.Contains(said, c.say) {
				t.Errorf("退出码 %d，应拒绝并说明 %q；输出 %s", code, c.say, said)
			}
			if after := fingerprint(t, box); !maps.Equal(before, after) {
				t.Errorf("拒绝时不应改动任何文件\n前 %v\n后 %v", before, after)
			}
		})
	}
}

func TestBuildExportsTheSite(t *testing.T) {
	box := t.TempDir()
	repo := box + "/repo"
	put(t, repo+"/docs/a.md", "# 甲\n[乙](specs/b.md)")
	put(t, repo+"/docs/specs/b.md", "# 乙")
	like, err := os.Stat(mkdir(t, box+"/like")) // 同一 umask 下新建目录应有的权限
	do(t, err)

	// check 核对导出目录恰好是渲染结果加标记文件，且旁边没有残留
	check := func(out string) {
		t.Helper()
		source := fingerprint(t, repo)
		if code, said := runBuild(repo, out); code != exitOK || !strings.Contains(said, "repo 的离线站已导出到") {
			t.Fatalf("退出码 %d；输出 %s", code, said)
		}
		root, err := os.OpenRoot(repo)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		site, err := model.Scan(root, "repo")
		if err != nil {
			t.Fatal(err)
		}
		want, err := render.Render(site, root, render.Options{})
		if err != nil {
			t.Fatal(err)
		}
		files := 0
		for name, got := range fingerprint(t, out) {
			if got == "目录" || name == marker {
				continue
			}
			if files++; got != digest(string(want[filepath.ToSlash(name)])) {
				t.Errorf("%s 与渲染结果不同", name)
			}
			if strings.Contains(name, "mermaid") {
				t.Errorf("没有图的仓库不应带 %s", name)
			}
		}
		if _, err := os.Stat(filepath.Join(out, marker)); err != nil || files != len(want) {
			t.Errorf("导出 %d 个文件，应为 %d；标记 %v", files, len(want), err)
		}
		if info, _ := os.Stat(out); info.Mode() != like.Mode() {
			t.Errorf("导出目录的权限是 %v，应为 %v", info.Mode(), like.Mode())
		}
		if left := leftovers(t, filepath.Dir(out)); left != nil {
			t.Errorf("残留 %v", left)
		}
		if !maps.Equal(source, fingerprint(t, repo)) {
			t.Error("导出改动了源仓库")
		}
	}
	check(box + "/new/deep/site")
	check(mkdir(t, box+"/empty"))
	put(t, box+"/empty/docs/stale.html", "上次导出的旧页面")
	put(t, repo+"/docs/a.md", "# 甲改")
	check(box + "/empty") // 带标记，整个替换
	check(link(t, mkdir(t, box+"/real"), box+"/alias") + "/site")
}

// at 在到达 name 阶段时执行一次 do，用来在检查与提交之间改动现场。
func at(t *testing.T, name string, do func()) {
	t.Helper()
	old := stage
	t.Cleanup(func() { stage = old })
	stage = func(now string) {
		if now == name {
			stage = old
			do()
		}
	}
}

// swapFails 让第 n 次及以后的对换失败。
func swapFails(t *testing.T, n int) {
	t.Helper()
	old := exchange
	t.Cleanup(func() { exchange = old })
	exchange = func(dir *os.Root, a, b string) error {
		if n--; n <= 0 {
			return errors.New("对换失败")
		}
		return old(dir, a, b)
	}
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, marker+"-*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func do(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// 检查之后、提交之前，用户在目标处放了东西、换了目录或撤掉标记：一律拒绝，用户的内容原样留着，临时目录清干净。
func TestBuildNeverReplacesWhatItDidNotCheck(t *testing.T) {
	for name, c := range map[string]struct {
		set    func(site string) // 导出前的目标
		change func(site string) // 中途的改动
	}{
		"空目录里放进文件":   {func(site string) { mkdir(t, site) }, func(site string) { put(t, site+"/note.txt", "我的") }},
		"空目录变成带标记的":  {func(site string) { mkdir(t, site) }, func(site string) { put(t, site+"/"+marker, "别的导出") }},
		"原本没有，出现目录":  {func(string) {}, func(site string) { put(t, site+"/note.txt", "我的") }},
		"原本没有，出现空目录": {func(string) {}, func(site string) { mkdir(t, site) }},
		"原本没有，出现文件":  {func(string) {}, func(site string) { put(t, site, "我的") }},
		"原本没有，出现软链":  {func(string) {}, func(site string) { link(t, mkdir(t, site+"-real"), site) }},
		"带标记的目录被换掉": {func(site string) { put(t, site+"/"+marker, "") }, func(site string) {
			do(t, os.Rename(site, site+"-moved"))
			put(t, site+"/"+marker, "另一个")
			put(t, site+"/note.txt", "我的")
		}},
		"带标记的目录换成文件": {func(site string) { put(t, site+"/"+marker, "") }, func(site string) {
			do(t, os.Rename(site, site+"-moved"))
			put(t, site, "我的")
		}},
		"标记被撤掉": {func(site string) { put(t, site+"/"+marker, ""); put(t, site+"/note.txt", "我的") }, func(site string) { do(t, os.Remove(site+"/"+marker)) }},
	} {
		for _, when := range []string{"written", "commit"} {
			t.Run(name+"/"+when, func(t *testing.T) {
				box := t.TempDir()
				put(t, box+"/repo/docs/a.md", "# 甲")
				site := box + "/site"
				c.set(site)
				var want map[string]string
				at(t, when, func() {
					c.change(site)
					want = fingerprint(t, box)
					maps.DeleteFunc(want, func(p, _ string) bool { return strings.HasPrefix(p, marker+"-") })
				})
				swapFails(t, 1) // 提交前就看得出来，不该先换上再换回
				code, said := runBuild(box+"/repo", site)
				if code != exitFailure || !strings.Contains(said, "拒绝导出到") {
					t.Errorf("退出码 %d，应拒绝；输出 %s", code, said)
				}
				if got := fingerprint(t, box); want == nil || !maps.Equal(got, want) {
					t.Errorf("用户的内容变了或有残留\n应为 %v\n实际 %v", want, got)
				}
			})
		}
	}
}

// 对换之后才放进旧目录的文件也不能丢：空目录只按空目录删。
func TestBuildNeverDeletesLateFiles(t *testing.T) {
	for _, when := range []string{"swapped", "cleaning"} {
		box := t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		mkdir(t, box+"/site")
		at(t, when, func() { put(t, leftovers(t, box)[0]+"/note.txt", "我的") })
		code, said := runBuild(box+"/repo", box+"/site")
		if when == "swapped" { // 还没确认，换回去
			if body, _ := os.ReadFile(box + "/site/note.txt"); code != exitFailure || string(body) != "我的" || leftovers(t, box) != nil {
				t.Errorf("%s: 退出码 %d，note.txt = %q，残留 %v；输出 %s", when, code, body, leftovers(t, box), said)
			}
			continue
		}
		left := leftovers(t, box) // 已生效，旧目录留着并说明位置
		if code != exitOK || len(left) != 1 || !strings.Contains(said, "新站点已生效") || !strings.Contains(said, filepath.Base(left[0])) {
			t.Fatalf("%s: 退出码 %d，残留 %v；输出 %s", when, code, left, said)
		}
		if body, _ := os.ReadFile(left[0] + "/note.txt"); string(body) != "我的" {
			t.Errorf("%s: note.txt = %q", when, body)
		}
	}
}

// --repo 的软链或目标的上级目录中途改指，写入都不能落到任何一个仓库。
func TestBuildSurvivesPathSwitches(t *testing.T) {
	relink := func(to, at string) {
		do(t, os.Remove(at))
		link(t, to, at)
	}
	for name, c := range map[string]struct {
		when, out string
		change    func(box string)
	}{
		"--repo 改指别仓，目标在原仓": {"rendered", "/a/docs/site", func(box string) { relink(box+"/b", box+"/current") }},
		"--repo 改指别仓，目标在新仓": {"rendered", "/b/docs/site", func(box string) { relink(box+"/b", box+"/current") }},
		"--repo 改指别仓，目标在外面": {"rendered", "/out/site", func(box string) { relink(box+"/b", box+"/current") }},
		"--repo 写完后才改指":     {"written", "/out/site", func(box string) { relink(box+"/b", box+"/current") }},
		"上级目录核对后换成回仓软链": {"located", "/out/site", func(box string) {
			do(t, os.Rename(box+"/out", box+"/moved"))
			link(t, box+"/a/docs", box+"/out")
		}},
		"上级目录核对后换成回仓软链，还缺一级": {"located", "/out/x/site", func(box string) { // 建目录之前就要停下
			do(t, os.Rename(box+"/out", box+"/moved"))
			link(t, box+"/a/docs", box+"/out")
		}},
		"上级目录写完后换成回仓软链": {"written", "/out/site", func(box string) {
			do(t, os.Rename(box+"/out", box+"/moved"))
			link(t, box+"/a/docs", box+"/out")
		}},
		"上级目录写完后换成另一个目录": {"written", "/out/site", func(box string) {
			do(t, os.Rename(box+"/out", box+"/moved"))
			mkdir(t, box+"/out")
		}},
		"缺少的上级目录抢先变成回仓软链": {"located", "/out/x/y/site", func(box string) { link(t, box+"/a/docs", box+"/out/x") }},
	} {
		t.Run(name, func(t *testing.T) {
			box := t.TempDir()
			put(t, box+"/a/docs/a.md", "# 甲")
			put(t, box+"/b/docs/b.md", "# 乙")
			mkdir(t, box+"/out")
			link(t, box+"/a", box+"/current")
			a, b := fingerprint(t, box+"/a"), fingerprint(t, box+"/b")
			untouched := func() bool {
				return maps.Equal(a, fingerprint(t, box+"/a")) && maps.Equal(b, fingerprint(t, box+"/b"))
			}
			hit, old := false, stage
			defer func() { stage = old }()
			stage = func(now string) {
				if now == "written" && !untouched() { // 写完再撤走也不行
					t.Error("临时文件写进了仓库")
				}
				if now == c.when {
					hit = true
					c.change(box)
				}
			}
			if code, said := runBuild(box+"/current", box+c.out); code != exitFailure || !hit {
				t.Errorf("退出码 %d，应拒绝；输出 %s", code, said)
			}
			if !untouched() {
				t.Errorf("写进了仓库: %v %v", fingerprint(t, box+"/a"), fingerprint(t, box+"/b"))
			}
			for _, dir := range []string{box, box + "/out", box + "/moved"} {
				if left := leftovers(t, dir); left != nil {
					t.Errorf("残留 %v", left)
				}
			}
		})
	}
}

// 路径里的 .. 要在跟随软链之后再算；先从文字上消掉会指到别处。
func TestBuildResolvesPathsLikeTheFileSystem(t *testing.T) {
	setup := func() string {
		box := t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		put(t, box+"/other/docs/b.md", "# 乙")
		link(t, box+"/repo/docs", box+"/jump")
		mkdir(t, box+"/site")
		return box
	}
	box := setup()
	before := fingerprint(t, box)
	for _, c := range []struct{ repo, out, say string }{
		{"/repo", "/jump/../site", "它在源仓库里"}, // 实为 repo/site，从文字上看是 box/site
		{"/repo", "/jump/../../other/../repo/x", "它在源仓库里"},
		{"/repo", "/jump/..", "它在源仓库里"},
		{"/jump/..", "/repo/site", "它在源仓库里"}, // --repo 实为 repo
		{"/repo", "/none/../site", "不能接 .."}, // 系统也打不开这样的路径
		{"/repo", "/repo/docs/a.md/../../../site", "not a directory"},
	} {
		if code, said := runBuild(box+c.repo, box+c.out); code != exitFailure || !strings.Contains(said, c.say) {
			t.Errorf("--repo %s --out %s: 退出码 %d，应说明 %q；输出 %s", c.repo, c.out, code, c.say, said)
		}
		if after := fingerprint(t, box); !maps.Equal(before, after) {
			t.Fatalf("--repo %s --out %s: 拒绝时改动了文件", c.repo, c.out)
		}
	}
	link(t, mkdir(t, box+"/far/deep"), box+"/hop")
	if code, said := runBuild(box+"/jump/..", box+"/hop/../site"); code != exitOK || !strings.Contains(said, "/far/site，") {
		t.Errorf("应导出到 far/site；退出码 %d；输出 %s", code, said)
	}
	if entries, _ := os.ReadDir(box + "/site"); len(entries) != 0 {
		t.Errorf("写到了文字上看起来的位置: %v", entries)
	}
	t.Chdir(box + "/hop") // 相对路径从真实的当前目录算起
	if code, said := runBuild("../../repo", "../rel"); code != exitOK || !strings.Contains(said, "/far/rel，") {
		t.Errorf("应导出到 far/rel；退出码 %d；输出 %s", code, said)
	}
}

// 反复导出时，读者任何时刻都能读到完整的一版。
func TestReadersNeverSeeAGap(t *testing.T) {
	box := t.TempDir()
	put(t, box+"/repo/docs/a.md", "# 甲")
	if code, said := runBuild(box+"/repo", box+"/site"); code != exitOK {
		t.Fatal(said)
	}
	stop, done := make(chan struct{}), make(chan int)
	for range 4 {
		go func() {
			missed := 0
			for {
				select {
				case <-stop:
					done <- missed
					return
				default:
					if _, err := os.Lstat(box + "/site"); err != nil {
						missed++
					}
					if f, err := os.OpenRoot(box + "/site"); err != nil {
						missed++
					} else {
						f.Close()
					}
				}
			}
		}()
	}
	for range 40 {
		if code, said := runBuild(box+"/repo", box+"/site"); code != exitOK {
			t.Error(said)
		}
	}
	close(stop)
	for range 4 {
		if missed := <-done; missed > 0 {
			t.Errorf("有 %d 次找不到站点", missed)
		}
	}
}

// 任何一步失败或取消，原站点都要原样留着；换不回去时两份都留着并说明位置。
func TestFailedBuildKeepsTheOldSite(t *testing.T) {
	setup := func(t *testing.T) (box string, before map[string]string) {
		box = t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		put(t, box+"/site/"+marker, "")
		put(t, box+"/site/index.html", "旧")
		return box, fingerprint(t, box)
	}
	same := func(t *testing.T, box string, before map[string]string) {
		t.Helper()
		if after := fingerprint(t, box); !maps.Equal(before, after) {
			t.Errorf("目录变了\n前 %v\n后 %v", before, after)
		}
	}
	t.Run("对换失败", func(t *testing.T) {
		box, before := setup(t)
		swapFails(t, 1)
		if code, said := runBuild(box+"/repo", box+"/site"); code != exitFailure || !strings.Contains(said, "导出失败: 对换失败") {
			t.Errorf("退出码 %d；输出 %s", code, said)
		}
		same(t, box, before)
	})
	t.Run("不支持对换", func(t *testing.T) {
		box, before := setup(t)
		old := exchange
		defer func() { exchange = old }()
		exchange = func(*os.Root, string, string) error { return &os.LinkError{Op: "rename", Err: errors.ErrUnsupported} }
		if code, said := runBuild(box+"/repo", box+"/site"); code != exitFailure || !strings.Contains(said, "不支持原子替换目录") {
			t.Errorf("退出码 %d；输出 %s", code, said)
		}
		same(t, box, before)
	})
	t.Run("换不回去", func(t *testing.T) {
		box, _ := setup(t)
		swapFails(t, 2)
		at(t, "swapped", func() { do(t, os.Remove(leftovers(t, box)[0]+"/"+marker)) }) // 迫使它换回去
		code, said := runBuild(box+"/repo", box+"/site")
		left := leftovers(t, box)
		if code != exitFailure || len(left) != 1 || !strings.Contains(said, "没有删除任何内容") || !strings.Contains(said, filepath.Base(left[0])) {
			t.Fatalf("退出码 %d，残留 %v；输出 %s", code, left, said)
		}
		if body, _ := os.ReadFile(left[0] + "/index.html"); string(body) != "旧" {
			t.Errorf("旧站点没有留下: %q", body)
		}
		if _, err := os.Stat(box + "/site/" + marker); err != nil {
			t.Errorf("新站点不见了: %v", err)
		}
	})
	for when, ctx := range map[string]func(cancel func()) string{
		"事先取消":  func(cancel func()) string { cancel(); return "" },
		"写完后取消": func(func()) string { return "written" },
		"提交前取消": func(func()) string { return "commit" },
	} {
		for _, out := range []string{"/site", "/new/deep"} {
			t.Run(when+out, func(t *testing.T) {
				box, before := setup(t)
				c, cancel := context.WithCancel(context.Background())
				if name := ctx(cancel); name != "" {
					at(t, name, cancel)
				} else {
					at(t, "written", func() { t.Error("已取消，不该继续写完") })
				}
				var said strings.Builder
				if code := run(c, []string{"build", "--repo", box + "/repo", "--out", box + out}, nil, &said, &said); code != exitFailure || !strings.Contains(said.String(), "已取消") {
					t.Errorf("退出码 %d；输出 %s", code, &said)
				}
				same(t, box, before)
			})
		}
	}
	t.Run("对换后取消", func(t *testing.T) { // 已生效，照常收尾
		box, _ := setup(t)
		c, cancel := context.WithCancel(context.Background())
		at(t, "swapped", cancel)
		var said strings.Builder
		if code := run(c, []string{"build", "--repo", box + "/repo", "--out", box + "/site"}, nil, &said, &said); code != exitOK || leftovers(t, box) != nil {
			t.Errorf("退出码 %d，残留 %v；输出 %s", code, leftovers(t, box), &said)
		}
	})
	t.Run("写不进去", func(t *testing.T) {
		box, before := setup(t)
		root, _, err := openRepo(box + "/repo")
		do(t, err)
		defer root.Close()
		for _, pages := range []map[string][]byte{
			{"a": nil, "a/b": nil}, // a 不能既是文件又是目录
			{"docs/A.html": []byte("大"), "docs/a.html": []byte("小")}, {"Docs/a.html": nil, "docs/b.html": nil}, {"docs/\u00e9.html": nil, "docs/e\u0301.html": nil},
		} {
			names := slices.Sorted(maps.Keys(pages))
			if _, err := os.Stat(strings.ToUpper(box)); err != nil && names[0] != "a" {
				continue // 磁盘区分大小写，这些名字各是各的
			}
			c := &command{ctx: context.Background(), stderr: io.Discard}
			for range 5 { // 与 map 的遍历次序无关
				if _, err := c.export(root, box+"/repo", box+"/site", pages); err == nil || !strings.Contains(err.Error(), "重名") {
					t.Errorf("%q 应报重名: %v", names, err)
				}
				same(t, box, before)
			}
		}
	})
}

// 新站点已生效、只是旧文件删不净：说清楚两者各在哪里，按成功退出。
func TestBuildReportsLeftovers(t *testing.T) {
	for name, block := range map[string]func(t *testing.T, locked string){
		"注入失败": func(t *testing.T, _ string) { // root 用户不受目录权限约束，也能复现
			old := remove
			t.Cleanup(func() { remove = old })
			remove = func(dir *os.Root, name string) error {
				if name == "old.html" {
					return errors.New("删不掉")
				}
				return old(dir, name)
			}
		},
		"目录只读": func(t *testing.T, locked string) {
			if os.Geteuid() == 0 {
				t.Skip("root 用户不受目录权限约束")
			}
			do(t, os.Chmod(locked, 0o500))
		},
	} {
		t.Run(name, func(t *testing.T) {
			box := t.TempDir()
			put(t, box+"/repo/docs/a.md", "# 甲")
			put(t, box+"/site/"+marker, "")
			put(t, box+"/site/locked/old.html", "旧")
			block(t, box+"/site/locked")
			code, said := runBuild(box+"/repo", box+"/site")
			left := leftovers(t, box)
			if len(left) != 1 {
				t.Fatalf("残留 %v；输出 %s", left, said)
			}
			defer os.Chmod(left[0]+"/locked", 0o700)
			if code != exitOK || !strings.Contains(said, "新站点已生效，但原目录未能删净") || !strings.Contains(said, filepath.Base(left[0])) || !strings.Contains(said, "的离线站已导出到") || strings.Contains(said, "导出失败") {
				t.Errorf("退出码 %d；输出 %s", code, said)
			}
			if body, _ := os.ReadFile(left[0] + "/locked/old.html"); string(body) != "旧" {
				t.Errorf("残留的内容 = %q", body)
			}
			if _, err := os.Stat(left[0] + "/" + marker); err != nil { // 标记最后才删，残留仍认得出来历
				t.Error(err)
			}
			if _, err := os.Stat(box + "/site/docs/a.html"); err != nil {
				t.Error(err)
			}
		})
	}
}

// 每个阶段都让现场变一次样：用户的文件一个不少，认不出来历的目录既不移动也不删除，更不劝用户去删。
func TestBuildKeepsWhatItCannotIdentify(t *testing.T) {
	const old = "旧站" // 旧站首页的内容
	tmp := func(t *testing.T, box string) string {
		t.Helper()
		left := leftovers(t, box)
		if len(left) != 1 {
			t.Fatalf("临时目录有 %v", left)
		}
		return left[0]
	}
	mine := func(t *testing.T, dir string) { put(t, dir+"/note.txt", "我的") }
	unmark := func(t *testing.T, dir string) { do(t, os.Remove(dir+"/"+marker)) }
	recase := func(t *testing.T, dir string) { // 还是同一个文件，只改名字的大小写；下次导出不会认它
		do(t, os.Rename(dir+"/"+marker, dir+"/x"))
		do(t, os.Rename(dir+"/x", dir+"/"+strings.ToUpper(marker)))
	}
	none, empty, marked := func(*testing.T, string) {}, func(t *testing.T, box string) { mkdir(t, box+"/site") }, func(t *testing.T, box string) {
		put(t, box+"/site/"+marker, "")
		put(t, box+"/site/index.html", old)
	}
	type steps map[string]func(t *testing.T, box string)
	for name, c := range map[string]struct {
		set  func(t *testing.T, box string)
		do   steps
		code int
		say  string            // 输出里应有的话
		want map[string]string // 结束后应有的文件，路径里的 TMP 是临时目录；空串表示不该有
	}{
		// M2-1 清理前重新核对旧目录
		"清理前，空的旧目录处换成文件": {empty, steps{"cleaning": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			put(t, at, "我的")
		}}, exitOK, "新站点已生效，但原目录未能删净", map[string]string{"TMP": "我的", "site/index.html": "*"}},
		"清理前，空的旧目录处换成另一个空目录": {empty, steps{"cleaning": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mkdir(t, at)
		}}, exitOK, "新站点已生效，但原目录未能删净", map[string]string{"TMP": "目录", "site/index.html": "*"}},
		"清理前，空的旧目录里放进带标记的内容": {empty, steps{"cleaning": func(t *testing.T, box string) {
			put(t, tmp(t, box)+"/"+marker, "别的导出")
			mine(t, tmp(t, box))
		}}, exitOK, "新站点已生效，但原目录未能删净", map[string]string{"TMP/note.txt": "我的", "TMP/" + marker: "别的导出"}},
		"清理前，源仓库被挪走": {marked, steps{"cleaning": func(t *testing.T, box string) { do(t, os.Rename(box+"/repo", box+"/moved")) }}, exitOK,
			"新站点已生效，但原目录未能删净", map[string]string{"TMP/index.html": old, "site/index.html": "*"}},
		"清理前，旧站撤掉标记": {marked, steps{"cleaning": func(t *testing.T, box string) {
			unmark(t, tmp(t, box))
			mine(t, tmp(t, box))
		}}, exitOK, "新站点已生效，但原目录未能删净", map[string]string{"TMP/note.txt": "我的", "TMP/index.html": old, "site/index.html": "*"}},
		"清理前，旧站换成另一个带标记的": {marked, steps{"cleaning": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			put(t, at+"/"+marker, "")
			mine(t, at)
		}}, exitOK, "新站点已生效，但原目录未能删净", map[string]string{"TMP/note.txt": "我的", "moved/index.html": old}},
		"清理前，旧站被用户挪走": {marked, steps{"cleaning": func(t *testing.T, box string) {
			do(t, os.Rename(tmp(t, box), box+"/moved"))
		}}, exitOK, "的离线站已导出到", map[string]string{"TMP": "", "moved/index.html": old, "site/index.html": "*"}},
		"清理前，新站被换掉": {marked, steps{"cleaning": func(t *testing.T, box string) { // 旧站已是仅存的一份
			do(t, os.Rename(box+"/site", box+"/moved"))
			mine(t, box+"/site")
		}}, exitFailure, "没有删除任何内容", map[string]string{"TMP/index.html": old, "site/note.txt": "我的"}},

		// M2-4 回滚前核对新站
		"要换回时，新站已被换成用户目录": {marked, steps{"swapped": func(t *testing.T, box string) {
			unmark(t, tmp(t, box))
			do(t, os.Rename(box+"/site", box+"/moved"))
			mine(t, box+"/site")
		}}, exitFailure, "没有删除任何内容", map[string]string{"site/note.txt": "我的", "TMP/index.html": old, "moved/index.html": "*"}},
		"要换回时，新站已被换成带标记的目录": {marked, steps{"swapped": func(t *testing.T, box string) {
			unmark(t, tmp(t, box))
			do(t, os.Rename(box+"/site", box+"/moved"))
			put(t, box+"/site/"+marker, "")
			mine(t, box+"/site")
		}}, exitFailure, "没有删除任何内容", map[string]string{"site/note.txt": "我的", "TMP/index.html": old, "moved/index.html": "*"}},
		"对换后，旧站好好的，新站被换掉": {marked, steps{"swapped": func(t *testing.T, box string) {
			do(t, os.Rename(box+"/site", box+"/moved"))
			mine(t, box+"/site")
		}}, exitFailure, "没有删除任何内容", map[string]string{"site/note.txt": "我的", "TMP/index.html": old}},
		"对换后，旧站处换成用户目录": {marked, steps{"swapped": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mine(t, at)
		}}, exitFailure, "没有删除任何内容", map[string]string{"TMP/note.txt": "我的", "TMP/index.html": "", "site/index.html": "*", "site/note.txt": "", "moved/index.html": old}},
		"对换后，旧站处换成文件": {marked, steps{"swapped": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			put(t, at, "我的")
		}}, exitFailure, "没有删除任何内容", map[string]string{"TMP": "我的", "site/index.html": "*", "moved/index.html": old}},
		"对换后，空的旧目录处换成用户目录": {empty, steps{"swapped": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mine(t, at)
		}}, exitFailure, "没有删除任何内容", map[string]string{"TMP/note.txt": "我的", "site/index.html": "*", "site/note.txt": ""}},
		"对换后，旧站里多了文件": {marked, steps{"swapped": func(t *testing.T, box string) { // 仍是那个目录，换回去
			unmark(t, tmp(t, box))
			mine(t, tmp(t, box))
		}}, exitFailure, "拒绝导出到", map[string]string{"site/note.txt": "我的", "site/index.html": old, "TMP": ""}},
		"对换后，旧站被用户挪走": {marked, steps{"swapped": func(t *testing.T, box string) {
			do(t, os.Rename(tmp(t, box), box+"/moved"))
		}}, exitFailure, "没有删除任何内容", map[string]string{"site/index.html": "*", "moved/index.html": old, "TMP": ""}},
		"首次发布后，新站被换掉": {none, steps{"swapped": func(t *testing.T, box string) {
			do(t, os.Rename(box+"/site", box+"/moved"))
			mine(t, box+"/site")
		}}, exitFailure, "没有删除任何内容", map[string]string{"site/note.txt": "我的", "moved/index.html": "*"}},

		// M2-21 发布前核对临时目录
		"首次发布，临时目录换成空目录": {none, steps{"written": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mkdir(t, at)
		}}, exitFailure, "未做删除", map[string]string{"site": "", "TMP": "目录"}},
		"首次发布，临时目录撤掉标记": {none, steps{"written": func(t *testing.T, box string) { unmark(t, tmp(t, box)) }}, exitFailure, "未做删除", map[string]string{"site": "", "TMP/index.html": "*"}},
		"覆盖发布，临时目录换成空目录": {marked, steps{"written": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mkdir(t, at)
		}}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "TMP": "目录"}},
		"覆盖发布，临时目录撤掉标记": {marked, steps{"written": func(t *testing.T, box string) { unmark(t, tmp(t, box)) }}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "TMP/index.html": "*"}},
		"覆盖发布，提交前临时目录换成用户目录": {marked, steps{"commit": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mine(t, at)
		}}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "TMP/note.txt": "我的"}},
		"首次发布，临时目录的标记改了大小写": {none, steps{"written": func(t *testing.T, box string) { recase(t, tmp(t, box)) }}, exitFailure, "未做删除",
			map[string]string{"site": "", "TMP/index.html": "*"}},
		"覆盖发布，临时目录的标记改了大小写": {marked, steps{"written": func(t *testing.T, box string) { recase(t, tmp(t, box)) }}, exitFailure, "未做删除",
			map[string]string{"site/index.html": old, "TMP/index.html": "*"}},
		"覆盖发布，临时目录的标记换成别的文件": {marked, steps{"written": func(t *testing.T, box string) {
			put(t, tmp(t, box)+"/x", "别的导出")
			do(t, os.Rename(tmp(t, box)+"/x", tmp(t, box)+"/"+marker))
		}}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "TMP/" + marker: "别的导出"}},
		"覆盖发布，临时目录换成指向它的软链": {marked, steps{"written": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			link(t, "moved", at)
		}}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "moved/index.html": "*"}},
		"覆盖发布，临时目录换掉但标记搬了过来": {marked, steps{"written": func(t *testing.T, box string) {
			at := tmp(t, box)
			do(t, os.Rename(at, box+"/moved"))
			mine(t, at)
			do(t, os.Rename(box+"/moved/"+marker, at+"/"+marker))
		}}, exitFailure, "未做删除", map[string]string{"site/index.html": old, "TMP/note.txt": "我的"}},
		"覆盖发布，临时目录被挪走": {marked, steps{"written": func(t *testing.T, box string) {
			do(t, os.Rename(tmp(t, box), box+"/moved"))
		}}, exitFailure, "拒绝导出到", map[string]string{"site/index.html": old, "moved/index.html": "*", "TMP": ""}},
	} {
		t.Run(name, func(t *testing.T) {
			box := t.TempDir()
			put(t, box+"/repo/docs/a.md", "# 甲")
			c.set(t, box)
			temp, hit := "", 0
			was := stage
			defer func() { stage = was }()
			stage = func(now string) {
				if left := leftovers(t, box); len(left) == 1 {
					temp = left[0]
				}
				if change := c.do[now]; change != nil {
					hit++
					change(t, box)
				}
			}
			code, said := runBuild(box+"/repo", box+"/site")
			if code != c.code || hit != len(c.do) || !strings.Contains(said, c.say) || strings.Contains(said, "请手动删除") {
				t.Errorf("退出码 %d，应为 %d 并说明 %q；输出 %s", code, c.code, c.say, said)
			}
			if done := strings.Contains(said, "的离线站已导出到"); done != (c.code == exitOK) {
				t.Errorf("报告成功 = %v；输出 %s", done, said)
			}
			got := fingerprint(t, box)
			for p, body := range c.want {
				p = strings.Replace(p, "TMP", filepath.Base(temp), 1)
				switch sum, there := got[p]; {
				case body == "":
					if there {
						t.Errorf("不该有 %s", p)
					}
				case !there || body == "目录" && sum != body || body != "目录" && body != "*" && sum != digest(body):
					t.Errorf("%s 变了或不见了，应为 %q；现有 %v", p, body, got)
				}
			}
		})
	}
}

// 源仓库中途被挪进要替换的目录，或上级目录中途被挪走：源仓库一个字不变，也不谎报成功。
func TestBuildSparesWhatMovedMeanwhile(t *testing.T) {
	setup := func(t *testing.T) string {
		box := t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		put(t, box+"/repo/README.md", "说明")
		put(t, box+"/out/site/"+marker, "")
		put(t, box+"/out/site/index.html", "旧")
		link(t, box+"/repo", box+"/current")
		return box
	}
	during := func(t *testing.T, when string, unseen bool, change func()) (hit *bool) {
		hit = new(bool)
		if (when == "written" || when == "commit") && !unseen { // 发布前就看得出来，不该先换上再换回
			at(t, "swapped", func() { t.Error("不该发布") })
		}
		at(t, when, func() { *hit = true; change() })
		return hit
	}
	for _, when := range []string{"written", "commit", "swapped", "cleaning"} {
		for _, into := range []string{"旧站", "新站"} {
			for _, relink := range []bool{false, true} { // --repo 的软链是否跟着改到新位置
				t.Run("源仓挪进"+into+"/"+when+map[bool]string{true: "/软链跟着改"}[relink], func(t *testing.T) {
					box := setup(t)
					before := fingerprint(t, box+"/repo")
					var held *os.Root // 不论挪到哪里，都从这个句柄核对
					held, err := os.OpenRoot(box + "/repo")
					do(t, err)
					defer held.Close()
					hit := during(t, when, into == "新站" && relink, func() { // 挪进临时目录、路径又都对得上，换上后才看得出来
						dir := box + "/out/site"
						if swapped := when == "swapped" || when == "cleaning"; swapped == (into == "旧站") {
							dir = leftovers(t, box+"/out")[0]
						}
						do(t, os.Rename(box+"/repo", dir+"/repo"))
						if relink {
							do(t, os.Remove(box+"/current"))
							link(t, dir+"/repo", box+"/current")
						}
					})
					code, said := runBuild(box+"/current", box+"/out/site")
					if !*hit || strings.Contains(said, "请手动删除") || code != exitOK && when == "cleaning" && into == "旧站" || code != exitFailure && when != "cleaning" && !(relink && when == "swapped" && into == "旧站") {
						t.Errorf("退出码 %d；输出 %s", code, said)
					}
					if when == "cleaning" && into == "旧站" { // 源仓在里面，一个文件都不能动手删
						if left := leftovers(t, box+"/out"); len(left) != 1 {
							t.Errorf("旧站应当留着，残留 %v", left)
						} else if body, _ := os.ReadFile(left[0] + "/index.html"); string(body) != "旧" {
							t.Errorf("旧站首页 = %q", body)
						}
					}
					for name, sum := range before {
						if sum == "目录" {
							continue
						}
						f, err := held.Open(name)
						if err != nil {
							t.Errorf("源仓库的 %s 不见了；输出 %s", name, said)
							continue
						}
						body, _ := io.ReadAll(f)
						f.Close()
						if digest(string(body)) != sum {
							t.Errorf("源仓库的 %s 变了", name)
						}
					}
				})
			}
		}
	}
	for _, when := range []string{"commit", "swapped", "cleaning"} {
		for _, first := range []bool{true, false} {
			t.Run("上级目录挪走/"+when+map[bool]string{true: "/首次发布"}[first], func(t *testing.T) {
				box := setup(t)
				if first {
					do(t, os.RemoveAll(box+"/out/site"))
				}
				before := fingerprint(t, box+"/out")
				hit := during(t, when, false, func() {
					do(t, os.Rename(box+"/out", box+"/moved"))
					mkdir(t, box+"/out")
				})
				code, said := runBuild(box+"/repo", box+"/out/site")
				if code != exitFailure || !*hit || !strings.Contains(said, "上级目录在导出期间被换掉了") || strings.Contains(said, "的离线站已导出到") || strings.Contains(said, "请手动删除") {
					t.Errorf("退出码 %d；输出 %s", code, said)
				}
				if got := fingerprint(t, box+"/out"); len(got) != 1 {
					t.Errorf("新的上级目录里不该有东西: %v", got)
				}
				if when != "cleaning" { // 还能还原，就当没导出过
					if got := fingerprint(t, box+"/moved"); !maps.Equal(got, before) {
						t.Errorf("原来的上级目录变了\n前 %v\n后 %v", before, got)
					}
					return
				}
				if left := leftovers(t, box+"/moved"); (len(left) == 1) == first || !strings.Contains(said, "没有删除任何内容") || !strings.Contains(said, "新站点：被挪走的原 ") {
					t.Errorf("残留 %v；输出 %s", left, said)
				}
			})
		}
	}
}

// 目录刚建好、还没打开时，源仓库被挪到了它的位置：不写进去，更不能当成自己建的删掉。
func TestBuildNeverEntersTheRepo(t *testing.T) {
	for name, docs := range map[string]string{"有文档": "# 甲", "空仓": ""} {
		for _, out := range []string{"/new/site", "/new/deep/site", "/site"} { // 最后一种挪到临时目录的位置
			for _, relink := range []bool{false, true} { // --repo 的软链是否跟着改到新位置
				t.Run(name+out+map[bool]string{true: "/软链跟着改"}[relink], func(t *testing.T) {
					box := t.TempDir()
					mkdir(t, box+"/repo")
					if docs != "" {
						put(t, box+"/repo/docs/a.md", docs)
					}
					link(t, "repo", box+"/current")
					repo, err := os.Stat(box + "/repo")
					do(t, err)
					before, moved := fingerprint(t, box+"/repo"), ""
					at(t, "written", func() { t.Error("不该继续写") })
					at(t, "made", func() {
						moved = box + "/new"
						if left := leftovers(t, box); left != nil {
							moved = left[0]
						}
						do(t, os.Rename(moved, box+"/moved"))
						do(t, os.Rename(box+"/repo", moved))
						if relink {
							do(t, os.Remove(box+"/current"))
							link(t, filepath.Base(moved), box+"/current")
						}
					})
					code, said := runBuild(box+"/current", box+out)
					if code != exitFailure || moved == "" || !strings.Contains(said, "未做删除") || !strings.Contains(said, filepath.Base(moved)) {
						t.Errorf("退出码 %d；输出 %s", code, said)
					}
					if now, err := os.Stat(moved); err != nil || !os.SameFile(now, repo) {
						t.Fatalf("源仓库不见了: %v；输出 %s", err, said)
					}
					if after := fingerprint(t, moved); !maps.Equal(before, after) {
						t.Errorf("源仓库变了\n前 %v\n后 %v", before, after)
					}
				})
			}
		}
	}
	t.Run("--out 的软链刚好改指", func(t *testing.T) { // 建下一级、写站点之前就停下
		box := t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		mkdir(t, box+"/real")
		link(t, "real", box+"/alias")
		before := fingerprint(t, box+"/repo")
		at(t, "written", func() { t.Error("不该继续写") })
		at(t, "made", func() {
			do(t, os.Remove(box+"/alias"))
			link(t, "repo/docs", box+"/alias")
		})
		code, said := runBuild(box+"/repo", box+"/alias/new/deep/site")
		if code != exitFailure || !strings.Contains(said, "/real/new 刚建好就无法确认，未做删除") || !maps.Equal(before, fingerprint(t, box+"/repo")) {
			t.Errorf("退出码 %d；输出 %s", code, said)
		}
		if got := fingerprint(t, box+"/real"); len(got) != 2 {
			t.Errorf("只该留下刚建的那一级: %v", got)
		}
	})
}

// --out 经过的软链在收尾时改指别处：用户给的路径已不通向新站，不能报成功，旧站也不动。
func TestBuildNoticesOutRelinked(t *testing.T) {
	for name, to := range map[string]string{"改指源仓": "repo/docs", "断链": "none", "改指别处": "other", "成了文件": ""} {
		for _, first := range []bool{true, false} {
			t.Run(name+map[bool]string{true: "/首次发布"}[first], func(t *testing.T) {
				box := t.TempDir()
				put(t, box+"/repo/docs/a.md", "# 甲")
				mkdir(t, box+"/real")
				mkdir(t, box+"/other")
				link(t, "real", box+"/alias")
				if !first {
					put(t, box+"/real/site/"+marker, "")
					put(t, box+"/real/site/index.html", "旧")
				}
				before := fingerprint(t, box+"/repo")
				at(t, "cleaning", func() {
					do(t, os.Remove(box+"/alias"))
					if to == "" {
						put(t, box+"/alias", "我的")
					} else {
						link(t, to, box+"/alias")
					}
				})
				code, said := runBuild(box+"/repo", box+"/alias/site")
				if code != exitFailure || !strings.Contains(said, "上级目录在导出期间被换掉了") || !strings.Contains(said, "没有删除任何内容") || !strings.Contains(said, "/real/site") || strings.Contains(said, "的离线站已导出到") {
					t.Errorf("退出码 %d；输出 %s", code, said)
				}
				if _, err := os.Stat(box + "/real/site/docs/a.html"); err != nil {
					t.Errorf("新站点应当留着: %v", err)
				}
				left := leftovers(t, box+"/real")
				if first {
					if left != nil {
						t.Errorf("残留 %v", left)
					}
				} else if len(left) != 1 {
					t.Errorf("旧站应当留着，残留 %v", left)
				} else if body, _ := os.ReadFile(left[0] + "/index.html"); string(body) != "旧" {
					t.Errorf("旧站首页 = %q", body)
				}
				if after := fingerprint(t, box+"/repo"); !maps.Equal(before, after) {
					t.Errorf("源仓库变了 %v", after)
				}
			})
		}
	}
}

// 收回自己新建的上级目录时，只删仍是自己建的那个空目录。
func TestBuildReclaimsOnlyItsOwnDirs(t *testing.T) {
	setup := func(t *testing.T) (string, map[string]string) {
		box := t.TempDir()
		put(t, box+"/repo/docs/a.md", "# 甲")
		put(t, box+"/repo/README.md", "说明")
		return box, fingerprint(t, box+"/repo")
	}
	t.Run("原处改放文件", func(t *testing.T) {
		box, _ := setup(t)
		at(t, "written", func() {
			do(t, os.Rename(box+"/new", box+"/moved"))
			put(t, box+"/new", "我的")
		})
		code, said := runBuild(box+"/repo", box+"/new/site")
		if body, _ := os.ReadFile(box + "/new"); code != exitFailure || string(body) != "我的" || !strings.Contains(said, "没有收回：") || !strings.Contains(said, "/new（") {
			t.Errorf("退出码 %d，new = %q；输出 %s", code, body, said)
		}
	})
	t.Run("刚建好就被换掉", func(t *testing.T) { // 还没认下来，不知道是谁的，只说明位置
		box, _ := setup(t)
		at(t, "made", func() {
			do(t, os.Rename(box+"/new", box+"/moved"))
			put(t, box+"/new", "我的")
		})
		code, said := runBuild(box+"/repo", box+"/new/site")
		if body, _ := os.ReadFile(box + "/new"); code != exitFailure || string(body) != "我的" || !strings.Contains(said, "/new 刚建好就无法确认，未做删除") {
			t.Errorf("退出码 %d，new = %q；输出 %s", code, body, said)
		}
	})
	t.Run("原处改成指向源仓的软链", func(t *testing.T) {
		box, before := setup(t)
		at(t, "written", func() {
			do(t, os.Rename(box+"/new", box+"/moved"))
			link(t, "repo", box+"/new")
		})
		code, said := runBuild(box+"/repo", box+"/new/README.md/site")
		if after := fingerprint(t, box+"/repo"); code != exitFailure || !maps.Equal(before, after) {
			t.Errorf("退出码 %d；源仓库\n前 %v\n后 %v\n输出 %s", code, before, after, said)
		}
	})
	t.Run("原处换成别的空目录", func(t *testing.T) {
		box, _ := setup(t)
		at(t, "written", func() {
			do(t, os.Rename(box+"/new", box+"/moved"))
			mkdir(t, box+"/new")
		})
		code, said := runBuild(box+"/repo", box+"/new/site")
		if _, err := os.Stat(box + "/new"); code != exitFailure || err != nil {
			t.Errorf("退出码 %d，%v；输出 %s", code, err, said)
		}
	})
}
