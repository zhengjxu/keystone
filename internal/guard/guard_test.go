package guard

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	gone = "\x00"                                                                     // 不建这个文件
	base = "`AGENTS.md` `CLAUDE.md` `GEMINI.md` `README.md` `docs/TREE.md` `docs/`\n" // 只登记必备文件的 TREE.md
)

// repo 新建一个合格的仓库，再按 files 增改：值以 -> 开头是软链，{box} 换成仓库的上级目录，那里有 out.md 与 out/。
// 没有给出 docs/TREE.md 时，自动登记 files 里的全部文件与目录。
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	box := t.TempDir()
	all := map[string]string{"AGENTS.md": "# A\n", "CLAUDE.md": "->AGENTS.md", "GEMINI.md": "->AGENTS.md", "README.md": "# R\n"}
	maps.Copy(all, files)
	if _, given := files["docs/TREE.md"]; !given {
		tree := base
		for name, text := range files {
			if text == gone {
				continue
			}
			tree += "- `" + name + "`\n"
			for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
				tree += "- `" + dir + "/`\n"
			}
		}
		all["docs/TREE.md"] = tree
	}
	put(t, box+"/out.md", "# 仓外\n")
	put(t, box+"/out/x.md", "# 仓外\n")
	for name, text := range all {
		if text != gone {
			put(t, box+"/repo/"+name, strings.ReplaceAll(text, "{box}", box))
		}
	}
	return box + "/repo"
}

func put(t *testing.T, name, text string) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(name), 0o755)
	if target, link := strings.CutPrefix(text, "->"); link && err == nil {
		err = os.Symlink(target, name)
	} else if err == nil {
		err = os.WriteFile(name, []byte(text), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, dir string) Report {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	cfg, err := Load(root, "")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Check(context.Background(), root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range slices.Concat(report.Errors, report.Warnings) {
		if f.Message == "" || strings.Contains(f.Message, "%!") {
			t.Errorf("文案有误: %+v", f)
		}
	}
	return report
}

// brief 把结果写成逐行的“规则 路径:行号”，提醒前加“警告”，已排序。
func brief(r Report) string {
	var out []string
	add := func(mark string, found []Finding) {
		for _, f := range found {
			s := mark + f.Rule + " " + f.Path
			if f.Line > 0 {
				s += fmt.Sprint(":", f.Line)
			}
			out = append(out, s)
		}
	}
	add("", r.Errors)
	add("警告 ", r.Warnings)
	slices.Sort(out)
	return strings.Join(out, "\n")
}

type files = map[string]string

// ruleCase 是一个仓库与检查它应得的全部结果。
type ruleCase struct {
	name  string
	files files
	want  string
}

// 每条规则都有违规与合规两面；期望列出全部结果，多报、漏报、行号不对都算错。
func TestRules(t *testing.T) {
	for _, c := range slices.Concat(baseCases(), syncCases()) {
		t.Run(c.name, func(t *testing.T) {
			r := check(t, repo(t, c.files))
			if got := brief(r); got != c.want {
				t.Errorf("得到:\n%s\n应为:\n%s\n详情: %+v", got, c.want, r)
			}
		})
	}
}

func baseCases() []ruleCase {
	long := func(n int) string { return strings.Repeat("x", n) }
	lines := func(n int) string { return strings.Repeat("x\n", n) }
	fenced := func(l string) string { return "```\n" + l + "\n```\n" }
	const adr, spec = "- **状态**：", "> **文档状态**："
	return []ruleCase{
		{"合格的仓库", files{"docs/specs/README.md": "", "docs/adr/0001-a.md": "", "docs/tasks/m1.md": "", "docs/IDEAS.md": "", "scripts/a.sh": "", "cmd/tool/main.go": ""}, ""},

		{"缺 AGENTS.md", files{"AGENTS.md": gone}, "harness AGENTS.md\ntree-stale AGENTS.md\ntree-stale CLAUDE.md\ntree-stale GEMINI.md"},
		{"入口缺失、是普通文件", files{"CLAUDE.md": gone, "GEMINI.md": "x"}, "harness CLAUDE.md\nharness GEMINI.md\ntree-stale CLAUDE.md"},
		{"入口指错", files{"CLAUDE.md": "->./AGENTS.md", "GEMINI.md": "->README.md"}, "harness CLAUDE.md\nharness GEMINI.md"},
		{"入口可以不要求", files{"CLAUDE.md": "x", configName: `{"require_harness_symlinks":false}`}, ""},
		{"入口可以增减", files{"CLAUDE.md": "x", "CODEX.md": "x", configName: `{"harness_symlinks":["CODEX.md"],"extra_allowed_root_files":["CODEX.md"]}`}, "harness CODEX.md"},

		{"根目录文件", files{"notes.txt": "", "lib": "->docs", "Makefile": "", ".hidden": "", "docs/TREE.md": base + "`lib/`"}, "root-file lib\nroot-file notes.txt"},
		{"与源码目录同名的文件", files{"src": "", "docs/TREE.md": base + "`src/`"}, "root-file src"},
		{"根目录文件可以放行", files{"notes.txt": "", configName: `{"extra_allowed_root_files":["notes.txt"]}`}, ""},
		{"根目录白名单", files{"scripts/a.sh": "", configName: `{"allowed_root_dirs":["docs"]}`}, "root-dir scripts"},
		{"根目录白名单也查没有入库的目录", files{"tmp/x": "", ".idea/x": "", ".github/x": "", "node_modules/x": "", "docs/TREE.md": base, configName: `{"allowed_root_dirs":["docs"],"extra_allowed_root_files":["lib"]}`, "lib": "->tmp"}, "root-dir tmp\ntree-unlisted " + configName + "\ntree-unlisted-dir lib"},
		{"根目录白名单可以追加", files{"scripts/a.sh": "", configName: `{"allowed_root_dirs":["docs"],"extra_allowed_root_dirs":["scripts"]}`}, ""},

		{"docs 是软链时不进入", files{"docs": "->manual", "manual/TREE.md": base, "manual/extra.md": "", "docs/TREE.md": gone}, "root-file docs\ntree-missing docs/TREE.md"},
		{"逐个登记的目录是软链时不进入", files{"scripts": "->tools", "Resources": "->tools", "tools/sub/a.sh": "", "docs/TREE.md": base + "`" + configName + "`", configName: `{"extra_tree_indexed_dirs":["Resources","Resources/sub"]}`}, "root-file Resources\nroot-file scripts"},
		{"逐个登记的目录经过软链或越出仓库时不进入", files{"Resources": "->tools", "tools/sub/a.sh": "", configName: `{"allowed_root_dirs":["docs","tools"],"tree_indexed_dirs":["Resources/sub","../out",".","no"]}`}, "root-file Resources"},
		{"源码目录里的软链只登记自己", files{"other/Child/x.go": "", "Sources/A": "->../other", "src/B": "->../other", "lib": "->other", "docs/TREE.md": base + "`Sources/` `Sources/A` `src/`"}, "root-file lib\ntree-unlisted-dir lib\ntree-unlisted-dir src/B"},

		{"docs 路径含空白", files{"docs/tasks/a b.md": "", "docs/tasks/全\u3000角.md": ""}, "docs-space docs/tasks/a b.md\ndocs-space docs/tasks/全\u3000角.md\ntree-unlisted docs/tasks/a b.md\ntree-unlisted docs/tasks/全\u3000角.md"},
		{"docs 太深", files{"docs/tasks/a/b.md": "", "docs/tasks/c.md": ""}, "docs-depth docs/tasks/a/b.md"},
		{"docs 深度可调", files{"docs/tasks/a/b.md": "", configName: `{"docs_max_depth":3}`}, ""},
		{"docs 深度 0 不是不限", files{"docs/CORE.md": "", configName: `{"docs_max_depth":0}`}, "docs-depth docs/CORE.md\ndocs-depth docs/TREE.md"},
		{"docs 平铺", files{"docs/extra.md": "", "docs/CORE.md": ""}, "docs-root-file docs/extra.md"},
		{"docs 平铺可以放行", files{"docs/extra.md": "", configName: `{"extra_allowed_docs_root_files":["extra.md"]}`}, ""},
		{"docs 野目录", files{"docs/wild/x.md": "", "docs/research/x.md": ""}, "docs-subdir docs/wild/x.md"},
		{"docs 目录名单为空即不限", files{"docs/wild/x.md": "", "docs/extra.md": "", configName: `{"allowed_docs_subdirs":[],"allowed_docs_root_files":[]}`}, ""},
		{"不受管的目录与隐藏文件", files{"docs/node_modules/a b.md": "", "docs/.obsidian/x.md": "", "docs/.x.md": "", "scripts/.x": "", "docs/TREE.md": base + "`scripts/`"}, ""},

		{"缺 TREE.md", files{"docs/TREE.md": gone, "docs/CORE.md": ""}, "tree-missing docs/TREE.md"},
		{"登记的不存在", files{"docs/TREE.md": base + "- `docs/no.md` `docs/没有.md` `docs/no.md`\n- ` scripts/ `"}, "tree-stale docs/no.md\ntree-stale docs/没有.md\ntree-stale scripts/"},
		{"注释与示意写法不算登记", files{"docs/TREE.md": base + "~~~\n`docs/no.md`\n```\n~~~\n<!-- `docs/a.md`\n`docs/b.md` --> `docs/<x>.md` `docs/*.md` `docs/adr/NNNN-x.md` `docs/v0/X.Y.md` `docs/…` `docs//a` `go test` `other/x` `.github/x`", ".github/a.yml": ""}, ""},
		{"登记不能越出仓库", files{"docs/TREE.md": base + "`docs/../../out.md` `docs/../../gone.md` `docs/../README.md`"}, "tree-stale docs/../../gone.md\ntree-stale docs/../../out.md"},
		{"登记通到仓外的软链，只看软链在不在", files{"scripts/a": "->../../out.md", "scripts/b": "->../../gone.md", "src/out": "->{box}/out", "docs/TREE.md": base + "`scripts/a` `scripts/b` `scripts/c` `src/` `src/out/` `src/out/x.md`"}, "tree-stale scripts/c\ntree-stale src/out/x.md"},
		{"含空白的写法不算登记", files{"docs/TREE.md": base + "`my file.txt` `全\u3000角.txt` ` `", configName: `{"extra_allowed_root_files":["my file.txt","全\u3000角.txt",""]}`}, "tree-unlisted " + configName},
		{"文件没登记", files{"docs/tasks/调研.md": "", "scripts/sub/a.py": "", "scripts/.gitignore": "", ".gitignore": "", configName: "{}", "docs/TREE.md": base + "<!-- `docs/tasks/调研.md` -->"},
			"tree-unlisted " + configName + "\ntree-unlisted .gitignore\ntree-unlisted docs/tasks/调研.md\ntree-unlisted scripts/.gitignore\ntree-unlisted scripts/sub/a.py"},
		{"逐个登记的目录可以增减", files{"scripts/a.sh": "", "Resources/r.txt": "", "tools/b.sh": "", "docs/TREE.md": base + "`" + configName + "`", configName: `{"tree_indexed_dirs":["tools"],"extra_tree_indexed_dirs":["Resources","tools","no"]}`}, "tree-unlisted Resources/r.txt\ntree-unlisted tools/b.sh"},
		{"没列为逐个登记的目录不用登记", files{"Resources/r.txt": "", "docs/TREE.md": base + "`Resources/` `scripts/no`"}, "tree-stale scripts/no"},
		{"入口增减后，要登记的也跟着变", files{"CLAUDE.md": "x", "CODEX.md": "->AGENTS.md", "docs/TREE.md": "`AGENTS.md` `README.md` `docs/TREE.md` `" + configName + "`", configName: `{"harness_symlinks":["CODEX.md"],"extra_allowed_root_files":["CODEX.md"]}`}, "tree-unlisted CODEX.md"},
		{"中文标点的文件名登记了", files{"docs/tasks/调研（一）·上.md": "", "docs/tasks/调研，二.md": ""}, "tree-unlisted docs/tasks/调研，二.md"},
		{"中文文件名登记了", files{"docs/tasks/调研.md": "", "docs/TREE.md": base + "| `docs/tasks/调研.md` | 摘要 |"}, ""},
		{"目录没登记", files{"src/core/deep/a.go": "", "src/main.go": "", "src/.x/y": "", "src/node_modules/z": "", "Sources/App/View/v.swift": "", "other/x/y": "", "docs/ui/p.html": "", "docs/TREE.md": base},
			"tree-unlisted-dir Sources\ntree-unlisted-dir Sources/App\ntree-unlisted-dir Sources/App/View\ntree-unlisted-dir docs/ui\ntree-unlisted-dir src\ntree-unlisted-dir src/core"},
		{"目录登记带不带斜杠都行", files{"src/core/a.go": "", "docs/TREE.md": base + "`src/` `src/core`"}, ""},

		{"不是 UTF-8", files{"docs/tasks/a.md": "\xff\xfe", "docs/tasks/b.md": "\uFEFF# B"}, "encoding docs/tasks/a.md"},
		{"TREE.md 不是 UTF-8 只报一次", files{"docs/TREE.md": "\xff", "docs/CORE.md": ""}, "encoding docs/TREE.md"},
		{"经过仓外的目录再退回来，不算仓内的文件", files{"src/main.go": "", "src/out": "->{box}/out", "docs/TREE.md": base + "`src/` `src/out` `src/out/` `src/out/.` `src/out/..` `src/out/../main.go` `src/out/../out/` `src/../..` `src/../../out.md`"},
			"tree-stale src/../..\ntree-stale src/../../out.md\ntree-stale src/out/..\ntree-stale src/out/../main.go\ntree-stale src/out/../out/"},
		{"软链把文件当目录走就不通", files{"docs/tasks/a.md": "->../../README.md/", "docs/tasks/b.md": "->../../README.md/.", "docs/tasks/c.md": "->../../README.md", "docs/tasks/d": "->../ui/", "docs/tasks/e": "->../ui/.", "docs/ui/p.html": ""},
			"tree-stale docs/tasks/a.md\ntree-stale docs/tasks/b.md\nunreadable docs/tasks/a.md\nunreadable docs/tasks/b.md"},
		{"登记时多写斜杠与点不影响", files{"docs/CORE.md": "", "docs/TREE.md": base + "`docs/CORE.md` `docs/CORE.md/` `docs/CORE.md/.` `docs/./CORE.md` `docs/..` `docs/CORE.md/..` `docs/no.md/`"}, "tree-stale docs/CORE.md/..\ntree-stale docs/no.md/"},
		{"软链通到仓外", files{"docs/tasks/a.md": "->../../../out.md", "docs/ui/p.png": "->{box}/out.md", "docs/tasks/dir": "->../../../out", "docs/tasks/c.md": "->a.md", "docs/tasks/d.md": "->../CORE.md", "docs/CORE.md": ""},
			"unreadable docs/tasks/a.md\nunreadable docs/tasks/c.md\nunreadable docs/ui/p.png"},
		{"软链通到仓外，那里没有文件也一样报", files{"docs/ui/a.png": "->../../../gone.png", "docs/ui/b.png": "->a.png", "docs/ui/c.png": "->/no/such.png", "docs/ui/d.png": "->none.png", "README.md": "->../gone.md"},
			"tree-stale docs/ui/d.png\nunreadable README.md\nunreadable docs/ui/a.png\nunreadable docs/ui/b.png\nunreadable docs/ui/c.png"},
		{"AGENTS.md 通到仓外", files{"AGENTS.md": "->../gone.md"}, "unreadable AGENTS.md"},
		{"TREE.md 通到仓外", files{"docs/TREE.md": "->../../gone.md"}, "unreadable docs/TREE.md"},
		{"绝对路径的软链指向仓内也不读", files{"docs/tasks/a.md": "->{box}/repo/README.md"}, "unreadable docs/tasks/a.md"},
		{"悬空的文档软链", files{"docs/tasks/a.md": "->no.md"}, "tree-stale docs/tasks/a.md\nunreadable docs/tasks/a.md"},
		{"AGENTS.md 是目录", files{"AGENTS.md": gone, "AGENTS.md/x": ""}, ""},

		{"断链", files{"docs/CORE.md": "[a](no.md) ![b](no.png)\n[c](TREE.md) [d](../README.md#x) [e](#x) [f](https://no.example/x) [g](MAILTO:x@y)\n[h](TREE.md \"标题\") [i](<TREE.md>) [j](/no/such)"},
			"broken-link docs/CORE.md:1\nbroken-link docs/CORE.md:1\nbroken-link docs/CORE.md:3"},
		{"代码与注释里的不算链接", files{"docs/CORE.md": "`[a](no)` ``[b](no)`` <!-- [c](no)\n[d](no) --> x\n```\n[e](no)\n```\n[f](no)"}, "broken-link docs/CORE.md:6"},
		{"围栏按 CommonMark 配对", files{"docs/CORE.md": "````\n```\n[a](no)\n````\n[b](no)\n    ```\n[c](no)\n``` x`y\n[d](no)\n~~~\n~~~ x\n[e](no)\n~~~~  \n[f](no)"}, "broken-link docs/CORE.md:14\nbroken-link docs/CORE.md:5\nbroken-link docs/CORE.md:7\nbroken-link docs/CORE.md:9"},
		{"链接里嵌套的括号与图片", files{"docs/tasks/a(1).md": "", "docs/CORE.md": "[a [b] c](no.md)\n[![图](no.png)](no.md)\n[x](tasks/a(1).md)\n[y](tasks/b(1).md)\n[![图](TREE.md)](https://x)", "docs/TREE.md": base + "`docs/CORE.md` `docs/tasks/a(1).md`"},
			"broken-link docs/CORE.md:1\nbroken-link docs/CORE.md:2\nbroken-link docs/CORE.md:2\nbroken-link docs/CORE.md:4"},
		{"带协议的都是外部链接", files{"docs/CORE.md": "[a](tel:1) [b](vscode://file/x) [c](FTP://x) [d](a:b.md)\n[e](1x:y)\n[f](中:y)"}, "broken-link docs/CORE.md:2\nbroken-link docs/CORE.md:3"},
		{"编码过的链接", files{"docs/tasks/a%zz.md": "", "docs/tasks/调 研.md": "", "docs/CORE.md": "[a](tasks/a%zz.md) [b](tasks/%E8%B0%83%20研.md)\n[c](tasks/b%zz.md) [d](tasks/%00.md) [e](tasks/%FF.txt)", "docs/tasks/\uFFFD.txt": "", "docs/TREE.md": base + "`docs/CORE.md`"},
			"broken-link docs/CORE.md:2\nbroken-link docs/CORE.md:2\ndocs-space docs/tasks/调 研.md\ntree-unlisted docs/tasks/a%zz.md\ntree-unlisted docs/tasks/调 研.md"},
		{"仓外的链接只看有没有", files{"docs/CORE.md": "[a](../../out.md) [b]({box}/out.md) [c](../../out/)\n[d](../../no.md)\n[e]({box}/no.md)"}, "broken-link docs/CORE.md:2\nbroken-link docs/CORE.md:3"},
		{"链接里的 .. 与末尾斜杠", files{"docs/CORE.md": "[a](no/../TREE.md) [b](TREE.md/) [c](TREE.md/../TREE.md) [d](./) [e](?x)"}, ""},
		{"先跟随软链再处理 ..", files{"docs/ln": "->../src/core", "src/core/x.go": "", "src/a.md": "", "docs/CORE.md": "[a](ln/../a.md)\n[b](ln/../TREE.md)"}, "broken-link docs/CORE.md:2"},
		{"悬空软链后接 ..", files{"docs/tasks/ln": "->../../src", "docs/CORE.md": "[a](tasks/ln/../README.md)\n[b](tasks/ln/../CORE.md)", "docs/TREE.md": base + "`docs/CORE.md`"}, "broken-link docs/CORE.md:2"},
		{"经绝对路径的软链通到仓外", files{"docs/tasks/ln": "->{box}/out", "docs/CORE.md": "[a](tasks/ln/x.md) [b](tasks/ln/../out.md)\n[c](tasks/ln/out.md)"}, "broken-link docs/CORE.md:2"},
		{"软链可以反复经过", files{"docs/self": "->.", "docs/jump": "->../other/sub", "other/sub/x": "", "docs/CORE.md": "[a](" + strings.Repeat("self/", 40) + "TREE.md)\n[b](" + strings.Repeat("self/", 40) + "jump/../TREE.md)"}, "broken-link docs/CORE.md:2"},
		{"绕圈的软链后接 ..", files{"docs/tasks/x": "->y", "docs/tasks/y": "->x", "docs/CORE.md": "[a](tasks/x/../../TREE.md)", "docs/TREE.md": base + "`docs/CORE.md`"}, "broken-link docs/CORE.md:1"},
		{"绕圈的软链", files{"docs/tasks/x": "->y", "docs/tasks/y": "->x", "docs/CORE.md": "[a](tasks/x)", "docs/TREE.md": base + "`docs/CORE.md`"}, "broken-link docs/CORE.md:1"},
		{"行号按 Python 的分行", files{"docs/CORE.md": "a\fb\vc\u2028d\u0085e\x1cf\r\n[a](no)"}, "broken-link docs/CORE.md:7"},

		{"禁用说法只管现行文档", files{"docs/CORE.md": "三端", "docs/tasks/a.md": "旧  说法", "docs/archive/b.md": "三端", "docs/adr/0001-a.md": adr + "Superseded by ADR-0002\n三端", "docs/specs/a.md": spec + "`[已合入 v1]`\n三端",
			configName: `{"banned_active_patterns":["三端"],"extra_banned_active_patterns":[{"pattern":"旧\\s+说法","reason":"改名了"}]}`}, "banned-pattern docs/CORE.md\nbanned-pattern docs/tasks/a.md\nmerged-spec docs/specs/a.md"},

		{"两种写法的禁用说法各报一次", files{"docs/CORE.md": "三端", configName: `{"banned_active_patterns":["三端"],"extra_banned_active_patterns":["三端",{"pattern":"三端"}]}`}, "banned-pattern docs/CORE.md\nbanned-pattern docs/CORE.md"},

		{"篇幅超限", files{"AGENTS.md": lines(4), "README.md": lines(4), "docs/CORE.md": lines(4), "docs/PROGRESS.md": lines(4),
			configName: `{"agents_max_lines":3,"agents_max_bytes":7,"readme_max_lines":3,"readme_max_bytes":7,"core_max_lines":3,"core_max_bytes":7,"progress_max_lines":3,"progress_max_bytes":7}`},
			"budget AGENTS.md\nbudget AGENTS.md\nbudget README.md\nbudget README.md\nbudget docs/CORE.md\nbudget docs/CORE.md\nbudget docs/PROGRESS.md\nbudget docs/PROGRESS.md"},
		{"篇幅到八成", files{"AGENTS.md": lines(120), "README.md": lines(8), "docs/CORE.md": lines(80), "docs/PROGRESS.md": lines(300), configName: `{"readme_max_bytes":20}`},
			"警告 budget AGENTS.md\n警告 budget README.md\n警告 budget docs/CORE.md\n警告 budget docs/PROGRESS.md"},
		{"篇幅不到八成", files{"AGENTS.md": lines(119), "README.md": lines(9999), "docs/CORE.md": lines(79), "docs/PROGRESS.md": lines(239)}, ""},
		{"篇幅按字节也算", files{"AGENTS.md": long(12289), "docs/CORE.md": strings.Repeat("中", 1639)}, "budget AGENTS.md\n警告 budget docs/CORE.md"},
		{"提醒比例可调，1 即关闭", files{"AGENTS.md": lines(75), "docs/CORE.md": lines(100), configName: `{"agents_warn_ratio":0.5,"core_warn_ratio":1}`}, "警告 budget AGENTS.md"},
		{"提醒比例 0 也是关闭", files{configName: `{"agents_warn_ratio":0}`}, ""},
		{"篇幅 0 即不限", files{"AGENTS.md": lines(9999), configName: `{"agents_max_lines":0,"agents_max_bytes":0}`}, ""},

		{"README 不越过 TREE.md", files{"docs/research/a.md": "", "docs/archive/b.md": "", "README.md": "[a](docs/TREE.md)\n[b](./docs/research/a.md) [c](docs/archive/%62.md#x)\n`[d](docs/archive/b.md)` [e](docs/archive/)"}, "readme-link README.md:2\nreadme-link README.md:2"},
		{"README 禁链看实际位置", files{"docs/research/a.md": "", "docs/archive/b.md": "", "old": "->docs/archive", "README.md": "[a](docs/tasks/../research/a.md)\n[b]({box}/repo/docs/research/a.md)\n[c](old/b.md)\n[d](../out.md)\n[e](docs/research/no.md)", configName: `{"extra_allowed_root_files":["old"],"readme_banned_link_prefixes":["docs/research","docs/archive","..",""]}`},
			"broken-link README.md:5\nreadme-link README.md:1\nreadme-link README.md:2\nreadme-link README.md:3\nreadme-link README.md:5"},
		{"README 禁链不看网址、锚点与内嵌图片", files{"docs/archive/b.png": "", "README.md": "[a](https://docs/archive/x) [b](#docs/archive/x) [c](?docs/archive/x)\n[![d](docs/archive/b.png)](https://x)", configName: `{"readme_banned_link_prefixes":["docs/archive/","https:/docs/"]}`}, ""},
		{"README 禁链可调", files{"docs/research/a.md": "", "README.md": "[b](docs/research/a.md)", configName: `{"readme_banned_link_prefixes":["docs/res"]}`}, ""},

		{"一行太长", files{"docs/PROGRESS.md": long(600) + "\n" + long(601), "docs/INTERFACE_CONTRACTS.md": strings.Repeat("中", 200) + "\n\n" + strings.Repeat("中", 201), "docs/CORE.md": long(601)},
			"line-bytes docs/INTERFACE_CONTRACTS.md:3\nline-bytes docs/PROGRESS.md:2"},
		{"行宽 0 即不限", files{"docs/PROGRESS.md": long(601), "docs/INTERFACE_CONTRACTS.md": long(601), configName: `{"progress_max_line_bytes":0,"contracts_max_line_bytes":0}`}, ""},

		{"契约只在围栏里查源码", files{"docs/INTERFACE_CONTRACTS.md": "public class A {\n" + fenced("public class A {") + "~~~\nCREATE TABLE a\n~~~"}, "contracts-code docs/INTERFACE_CONTRACTS.md:3\ncontracts-code docs/INTERFACE_CONTRACTS.md:6"},
		{"契约里的围栏按 CommonMark 配对", files{"docs/INTERFACE_CONTRACTS.md": "````public class A {\n```\npublic class A {\n# Changelog\n````\npublic class A {\n    ```\n# Changelog"}, "contracts-code docs/INTERFACE_CONTRACTS.md:3\ncontracts-heading docs/INTERFACE_CONTRACTS.md:8"},
		{"标题的大小写按 Unicode 规则比较", files{"docs/INTERFACE_CONTRACTS.md": "## APİ 变更\n## Apı 变更\n## api 变更\n## ΚΌΣΜΟΣ\n## ΣΆΒΒΑΤΟ\n## ΚΌΣΜΟΣ’Α", configName: `{"contracts_banned_headings":["API 变更","κόσμος","σάββατο"]}`},
			"contracts-heading docs/INTERFACE_CONTRACTS.md:3\ncontracts-heading docs/INTERFACE_CONTRACTS.md:4\ncontracts-heading docs/INTERFACE_CONTRACTS.md:5"},
		{"禁用说法只差一位大整数也算两条", files{"docs/CORE.md": "OLD", configName: `{"banned_active_patterns":[{"pattern":"OLD","_id":9007199254740992}],"extra_banned_active_patterns":[{"pattern":"OLD","_id":9007199254740993},{"_id":9007199254740992,"pattern":"OLD"}]}`},
			"banned-pattern docs/CORE.md\nbanned-pattern docs/CORE.md"},
		{"契约可以追加源码写法", files{"docs/INTERFACE_CONTRACTS.md": fenced("func A()"), configName: `{"extra_contracts_banned_fenced_patterns":["^func |^\u0060{3}"]}`}, "contracts-code docs/INTERFACE_CONTRACTS.md:2"},
		{"契约没有变更台账", files{"docs/INTERFACE_CONTRACTS.md": "# 契约\n## 2. 接口变更台账\n### CHANGELOG（旧）\nChangelog\n" + fenced("# Changelog")}, "contracts-heading docs/INTERFACE_CONTRACTS.md:2\ncontracts-heading docs/INTERFACE_CONTRACTS.md:3"},
		{"契约禁用标题可调", files{"docs/INTERFACE_CONTRACTS.md": "## Changelog\n## 历史", configName: `{"contracts_banned_headings":["# 历史","#"]}`}, "contracts-heading docs/INTERFACE_CONTRACTS.md:2"},

		{"ADR 太长", files{"docs/adr/0001-a.md": long(6145), "docs/adr/0002-b.md": long(6144), "docs/adr/0003-c.md": adr + "Superseded\n" + long(6145), "docs/adr/0004-d.md": adr + "Superseded中\n" + long(6145), "docs/adr/README.md": long(6145), configName: `{"check_adr_index_sync":false}`},
			"adr-size docs/adr/0001-a.md\nadr-size docs/adr/0004-d.md"},
		{"ADR 长度 0 即不限", files{"docs/adr/0001-a.md": long(6145), configName: `{"active_adr_max_bytes":0}`}, ""},

		{"现行 Spec 太多", files{"docs/specs/a.md": "", "docs/specs/b.md": "", "docs/specs/c.md": spec + "[现行]", "docs/specs/d.md": "", "docs/specs/e.md": ""}, "警告 active-specs docs/specs"},
		{"归档与索引不计入", files{"docs/specs/a.md": "", "docs/specs/b.md": "", "docs/specs/c.md": "", "docs/specs/d.md": "", "docs/specs/e.md": spec + "[历史归档]", "docs/specs/README.md": ""}, ""},
		{"现行 Spec 份数 0 即不限", files{"docs/specs/a.md": "", "docs/specs/b.md": "", "docs/specs/c.md": "", "docs/specs/d.md": "", "docs/specs/e.md": "", configName: `{"max_active_specs":0}`}, ""},
	}
}

// chain 是一串共 hops 跳的软链：从 name 开始，经过 other/ 里的若干跳，最后指向 end（相对于 other/）。
func chain(name string, hops int, end string) files {
	all, dir := files{}, strings.Repeat("../", strings.Count(name, "/"))+"other/"
	for i := range hops - 1 {
		next := fmt.Sprint(filepath.Base(name), i)
		all[name] = "->" + dir + next
		name, dir = "other/"+next, ""
	}
	all[name] = "->" + end
	return all
}

// 软链多长都要分得清：通到仓外、仓内有、仓内没有、成环。os.Root 只跟 8 跳，系统只跟 32 或 40 跳。
func TestSymlinkChains(t *testing.T) {
	const name, outside, stale = "docs/tasks/p.png", "unreadable docs/tasks/p.png", "tree-stale docs/tasks/p.png"
	for _, hops := range []int{2, 8, 9, 50} {
		for end, listed := range map[string]string{
			"../../out.md": outside, "../../no.md": outside, "{box}/out.md": outside, "{box}/repo/README.md": outside, "../../repo/README.md": outside, "../docs/../../out.md": outside,
			"../README.md": "", "../docs/../README.md": "", "../docs/": "", "../docs/.": "", "../docs//TREE.md": "",
			"../README.md/": stale, "../README.md/.": stale, "../TREE.md/": stale, "no.md": stale, "../docs/no/../TREE.md": stale, "../README.md/../README.md": stale, "no/../../../out.md": stale, "../README.md/x": stale, "p.png0": stale,
		} {
			all := chain(name, hops, end)
			all["docs/TREE.md"] = base + "`" + name + "`"
			if got := brief(check(t, repo(t, all))); got != listed {
				t.Errorf("%d 跳到 %s，已登记: 得到:\n%s\n应为:\n%s", hops, end, got, listed)
			}
			want := strings.TrimPrefix(listed, stale) // 图片可以不登记
			all["docs/TREE.md"] = base
			if got := brief(check(t, repo(t, all))); got != want {
				t.Errorf("%d 跳到 %s，没登记: 得到:\n%s\n应为:\n%s", hops, end, got, want)
			}
		}
	}
	// 仓内的长链照常读取与进出
	all := files{"other/A.md": "[a](../no.md)", "other/sub/x": "", "docs/tasks/a.md": "", "src/a.go": "", "other/ln/b": "->../../../out.md", "docs/TREE.md": base + "`docs/tasks/a.md` `docs/tasks/dir/` `docs/tasks/dir/b` `src/` `src/out/`"}
	for _, more := range []files{chain("AGENTS.md", 9, "A.md"), chain("docs/tasks/a.md", 9, "A.md"), chain("src/sub", 9, "sub"), chain("src/out", 9, "../../out"), chain("docs/tasks/dir", 9, "ln")} {
		maps.Copy(all, more)
	}
	if got := brief(check(t, repo(t, all))); got != "broken-link AGENTS.md:1\nbroken-link docs/tasks/a.md:1\ntree-unlisted-dir src/sub" {
		t.Errorf("得到:\n%s", got)
	}
}

// 读不了的内容要报告，不能当成没有问题；管道不能让检查一直等下去。
func TestUnreadable(t *testing.T) {
	dir := repo(t, files{"docs/tasks/a.md": "", "docs/adr/0001-a.md": "", "docs/adr/0002-b.md": "", "docs/ui/p.html": "", "src/a.go": ""})
	want := []string{}
	if _, err := exec.LookPath("mkfifo"); err == nil {
		os.Remove(dir + "/docs/tasks/a.md")
		if err := exec.Command("mkfifo", dir+"/docs/tasks/a.md").Run(); err != nil {
			t.Fatal(err)
		}
		want = append(want, "unreadable docs/tasks/a.md")
	}
	if os.Getuid() > 0 { // root 与 Windows 不受文件权限限制
		lock := func(name string, mode fs.FileMode) {
			if err := os.Chmod(dir+"/"+name, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(dir+"/"+name, mode) })
		}
		lock("docs/adr/0001-a.md", 0o644)
		lock("docs/ui", 0o755)
		lock("src", 0o755)
		want = append(want, "unreadable docs/adr/0001-a.md", "unreadable docs/ui", "tree-stale docs/ui/p.html", "unreadable src", "tree-stale src/a.go")
	}
	slices.Sort(want)
	r := check(t, dir)
	for _, f := range r.Errors {
		if strings.Contains(f.Message, "软链") {
			t.Errorf("仓内读不了的文件不该说成软链: %+v", f)
		}
	}
	if got := brief(r); got != strings.Join(want, "\n") {
		t.Errorf("得到:\n%s\n应为:\n%s", got, strings.Join(want, "\n"))
	}
}

// 用相对路径打开仓库，结果也一样。
func TestRelativeRoot(t *testing.T) {
	t.Chdir(repo(t, files{"docs/CORE.md": "[a](no/../TREE.md) [b](../../out.md)\n[c](no.md)", "src/a.go": ""}))
	if got := brief(check(t, ".")); got != "broken-link docs/CORE.md:2" {
		t.Errorf("得到:\n%s", got)
	}
}

// 仓库路径里有软链加 .. 时，检查的仍是当初打开的那个目录。
func TestRootThroughSymlink(t *testing.T) {
	dir := gitRepo(t, files{".env": "", "docs/tasks/a.md": "[a](../CORE.md)"})
	box := filepath.Dir(dir)
	put(t, box+"/jump", "->repo/docs")
	t.Chdir(box)
	for _, name := range []string{box + "/jump/..", "jump/.."} {
		if got := brief(check(t, name)); got != "broken-link docs/tasks/a.md:1\nroot-file .env\ntracked-secret .env" {
			t.Errorf("%s: 得到:\n%s", name, got)
		}
	}
}

// 打开之后目录被换掉，就不能再按路径去查。
func TestRootReplaced(t *testing.T) {
	dir := repo(t, nil)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	for _, what := range []string{"移走", "替换"} {
		if _, err := Check(context.Background(), root, defaults()); err == nil || !strings.Contains(err.Error(), "替换") {
			t.Errorf("目录被%s后应报错，得到 %v", what, err)
		}
		put(t, dir+"/AGENTS.md", "")
	}
}

func TestCheckNeedsToFinish(t *testing.T) {
	root, err := os.OpenRoot(repo(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(ctx, root, defaults()); !errors.Is(err, context.Canceled) {
		t.Errorf("取消后应报错，得到 %v", err)
	}
	root.Close()
	if _, err := Check(context.Background(), root, defaults()); err == nil {
		t.Error("仓库打不开时应报错")
	}
}

// 报错要给出能照做的改法。
func TestMessages(t *testing.T) {
	dir := gitRepo(t, files{"CLAUDE.md": gone, "GEMINI.md": "x", ".env": "", "docs/tasks/a.md": "[a](no.md)", "docs/tasks/b.md": "->../../../out.md", "docs/CORE.md": "三端",
		"docs/adr/README.md": grid("| ADR | 状态 |", "| [2](0002-b.md) | Accepted |", "| [2](0002-b.md) | Accepted |"), "docs/adr/0001-a.md": "", "docs/adr/0002-b.md": "状态：Superseded", "docs/specs/a.md": "状态：已合入",
		"docs/tasks/c.md": "状态：已归档\n[a](./a.md)", "docs/IDEAS.md": grid("| 编号 | 状态 |", "| IDEA-1 | 待定 |", "| IDEA-1 | go |"),
		"docs/PROGRESS.md": "## 交接\n" + grid("| 提交 |", "| 1111111 |", "| TBD |"),
		configName:         `{"banned_active_patterns":[{"pattern":"三端","reason":"现在只有两端"}],"core_max_bytes":3,"progress_max_handoff_rows":1}`})
	want := map[string]string{
		"CLAUDE.md": "ln -s AGENTS.md CLAUDE.md", "GEMINI.md": "并入 AGENTS.md", ".env": `git rm --cached ".env"`,
		"docs/tasks/a.md": "no.md", "unreadable": "软链指向仓库外", "banned-pattern": "现在只有两端", "budget": "有 6 字节，上限 3",
		"adr-unlisted": "[0001-a](0001-a.md)", "adr-duplicate": "docs/adr/0002-b.md 已登记在第 3 行", "adr-status": "docs/adr/0002-b.md 开头已写明被取代或归档，但这里写着“Accepted”",
		"archived-task": "docs/archive/", "merged-spec": "docs/archive/", "sibling-link": "../tasks/a.md", "idea-duplicate": "第 3 行", "idea-status": "“待定”不在允许范围内，可用：inbox、assessing、go、parked、killed",
		"placeholder": "“TBD”", "handoff-rows": "有 2 行，上限 1", "unknown-commit": "1111111",
	}
	for _, f := range check(t, dir).Errors {
		for _, key := range []string{f.Path, f.Rule} {
			if strings.Contains(f.Message, want[key]) {
				delete(want, key)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("这些提示没有出现: %q", want)
	}
}

// 严格只读：连 .git 里的索引与各文件的修改时间都不变。
func TestCheckChangesNothing(t *testing.T) {
	dir := gitRepo(t, files{"docs/tasks/a.md": "->../../../out.md", "docs/CORE.md": "[a](no.md)", "docs/extra.md": "", "a.log": "", "src/a.go": "", configName: `{"allowed_root_dirs":["docs"],"agents_warn_ratio":0.001}`})
	put(t, dir+"/README.md", "# 索引里的状态已过时\n")
	before := snapshot(t, filepath.Dir(dir))
	if r := check(t, dir); len(r.Errors) == 0 || len(r.Warnings) == 0 {
		t.Errorf("应有违规与提醒: %+v", r)
	}
	if after := snapshot(t, filepath.Dir(dir)); !maps.Equal(before, after) {
		t.Errorf("检查改动了文件\n之前 %v\n之后 %v", before, after)
	}
}

// snapshot 记下每个文件与目录的权限、大小、修改时间与内容。
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var data []byte
		if info.Mode().IsRegular() {
			data, err = os.ReadFile(p)
		}
		out[p] = fmt.Sprint(info.Mode(), info.Size(), info.ModTime().UnixNano(), sha256.Sum256(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
