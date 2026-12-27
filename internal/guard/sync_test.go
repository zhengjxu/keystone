package guard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// grid 是一张表格：表头占第 1 行，数据从第 3 行起。
func grid(header string, rows ...string) string {
	return header + "\n" + strings.Repeat("|-", strings.Count(header, "|")-1) + "|\n" + strings.Join(rows, "\n") + "\n"
}

// syncCases 是各处状态须一致的规则。
func syncCases() []ruleCase {
	const active, superseded, status = "- **状态**：Accepted\n", "- **状态**：Superseded by ADR-0009\n", "> **文档状态**："
	const adr, progress, ideas = "docs/adr/README.md", "docs/PROGRESS.md", "docs/IDEAS.md"
	task := func(text string) files { return files{"docs/tasks/a.md": text} }
	spec := func(text string) files { return files{"docs/specs/a.md": text} }
	tree := func(rows ...string) string {
		return base + "`docs/adr/` `docs/specs/` `docs/adr/README.md` `docs/adr/0001-a.md` `docs/adr/0002-b.md` `docs/specs/a.md` `docs/specs/b.md`\n\n" + grid("| 路径 | 状态 |", rows...)
	}
	adrs := files{"docs/adr/0001-a.md": active, "docs/adr/0002-b.md": superseded}
	with := func(more files) files {
		all := files{}
		for _, from := range []files{adrs, more} {
			for name, text := range from {
				all[name] = text
			}
		}
		return all
	}
	return []ruleCase{
		{"ADR 都登记且状态一致", with(files{adr: grid("| ADR | 状态 |", "| [1](0001-a.md) | Accepted |", "| [2](0002-b.md) | 已被 0009 取代 |")}), ""},
		{"ADR 没登记、重复、状态两头不一致", with(files{"docs/adr/0003-c.md": "", adr: grid("| ADR | 状态 |", "| [1](0001-a.md) | 已取代 |", "| [2](./0002-b.md) | Accepted |", "| [1](0001-a.md#x) | Accepted |")}),
			"adr-duplicate docs/adr/README.md:5\nadr-status docs/adr/README.md:3\nadr-status docs/adr/README.md:4\nadr-unlisted docs/adr/0003-c.md"},
		{"ADR 表没有状态列也算登记", with(files{adr: grid("| ADR | 摘要 |", "| [1](0001-a.md) | 已取代 |", "| [2](0002-b.md) | x |", "| [1](0001-a.md) | x |")}), ""},
		{"ADR 以有状态列的表格为准", with(files{adr: grid("| ADR | 摘要 |", "| [1](0001-a.md) | x |", "| [2](0002-b.md) | x |") + "\n" + grid("| ADR | Status |", "| [1](0001-a.md) | Superseded |") + "\n" + grid("| ADR | 摘要 |", "| [1](0001-a.md) | x |")}), "adr-status docs/adr/README.md:8"},
		{"ADR 列表不算登记", with(files{adr: "- [1](0001-a.md)\n- [2](0002-b.md)\n"}), "adr-unlisted docs/adr/0001-a.md\nadr-unlisted docs/adr/0002-b.md"},
		{"没有 ADR 索引就不查", with(nil), ""},
		{"ADR 索引关闭检查", with(files{adr: "", configName: `{"check_adr_index_sync":false}`}), ""},
		{"ADR 索引不是 UTF-8", with(files{adr: "\xff"}), "encoding docs/adr/README.md"},
		{"ADR 目录配成不受管，读不了时仍报告", with(files{adr: "\xff", configName: `{"extra_ignored_dir_names":["adr"]}`}), "encoding docs/adr/README.md"},
		{"ADR 登记只认状态列以外的首个 ADR 链接", with(files{"docs/adr/0003-c.md": "", "docs/adr/0004-d.md": "", "docs/adr/0005-e.md": "", adr: grid("| 状态 | 说明 | ADR |",
			"| 已被 [3](0003-c.md) 取代 | `[3](0003-c.md)` [README](README.md) [站外](https://x/docs/adr/0003-c.md) [锚点](#0003-c.md) [别处](../TREE.md) | [2](../adr/%30002-b.md) [4](0004-d.md) |",
			"| Accepted | [![图](0005-e.md)](https://x) [没有](0009-z.md) | [4](0004-d.md) |",
			"| Accepted | [1](<0001-a.md> \"标题\") | |")}), "adr-unlisted docs/adr/0003-c.md\nadr-unlisted docs/adr/0004-d.md\nadr-unlisted docs/adr/0005-e.md\nbroken-link docs/adr/README.md:4"},
		{"ADR 状态列在最前也一样", with(files{adr: grid("| 状态 | ADR |", "| 已取代 | [1](0001-a.md) |", "| 已取代 | 待定 |", "| 已取代 | 待定 |", "| Superseded | [2](0002-b.md) |")}), "adr-status docs/adr/README.md:3"},
		{"ADR 行缺状态格算现行", with(files{adr: grid("| ADR | 摘要 | STATUS |", "| [1](0001-a.md) | x |", "| [2](0002-b.md) | x |")}), "adr-status docs/adr/README.md:4"},
		{"ADR 软链按实际文件算", files{"docs/adr/0001-a.md": active, "docs/adr/0002-b.md": "->0001-a.md", adr: grid("| ADR | 状态 |", "| [1](0001-a.md) | Accepted |", "| [2](0002-b.md) | Accepted |")}, "adr-duplicate docs/adr/README.md:4\nadr-unlisted docs/adr/0002-b.md"},
		{"ADR 不是 UTF-8 就不比状态", files{"docs/adr/0001-a.md": "\xff", adr: grid("| ADR | 状态 |", "| [1](0001-a.md) | 已取代 |")}, "encoding docs/adr/0001-a.md"},
		{"ADR 归档路径也算取代", files{"docs/adr/0001-a.md": active, adr: grid("| ADR | 状态 |", "| [1](0001-a.md) | Accepted |"), configName: `{"archive_paths":["docs/adr/0001-a.md"]}`}, "adr-status docs/adr/README.md:3"},

		{"正文里的占位符", files{progress: "见提交记录\ntbd.\nTBDs 中TBD TBD中 _TBD\n`TODO(SHA)`\n<SHA>\n\n```\nTBD\n```\n<!-- TBD --> 已提交"}, "placeholder docs/PROGRESS.md:1\nplaceholder docs/PROGRESS.md:2\nplaceholder docs/PROGRESS.md:4\nplaceholder docs/PROGRESS.md:5"},
		{"只有 git show 的示意写法不算占位符", files{progress: "`git show <sha>` 与 `GIT  show <sha>:docs/a.md`\n`git show <sha> x`\ngit show <sha>\n`git show <sha>:`"}, "placeholder docs/PROGRESS.md:2\nplaceholder docs/PROGRESS.md:3\nplaceholder docs/PROGRESS.md:4"},
		{"表格里的占位符每行报一次", files{progress: grid("| TBD | 提交 |", "| TBD | 见提交 |", "| 说明 `TBD` 的含义 | `见提交` |", "| 说明 `TBD` 的含义 | 已写 `<sha>` 与 `x` |", "| **`TBD`** | — |", "| ``TBD`` | — |", "| ``TBD` | — |", "| 说明 `TBD` 的含义 | — |", "| 说明 `x` TBD | — |", "| `a` 说明 `TBD` | — |")},
			"placeholder docs/PROGRESS.md:10\nplaceholder docs/PROGRESS.md:3\nplaceholder docs/PROGRESS.md:4\nplaceholder docs/PROGRESS.md:5\nplaceholder docs/PROGRESS.md:6\nplaceholder docs/PROGRESS.md:7"},
		{"占位符可调", files{progress: "TBD\nWİP wıp\nswip\na+b\nA+B\naab\n待办\n", configName: `{"progress_banned_placeholders":["","wip","a+b"],"extra_progress_banned_placeholders":["待办"]}`}, "placeholder docs/PROGRESS.md:2\nplaceholder docs/PROGRESS.md:4\nplaceholder docs/PROGRESS.md:5\nplaceholder docs/PROGRESS.md:7"},
		{"占位符清空即不查", files{progress: "TBD\n" + grid("| 提交 |", "| TBD |"), configName: `{"progress_banned_placeholders":[]}`}, ""},
		{"交接记录太多", files{progress: "## 交接\n" + grid("| 提交 |", "| — |") + "### 更早\n" + grid("| Commit |", "| — |", "| — |") + grid("| 事项 |", "| a |", "| b |"), configName: `{"progress_max_handoff_rows":2}`}, "handoff-rows docs/PROGRESS.md"},
		{"交接一节之外的不计入", files{progress: grid("| 提交 |", "| — |") + "#### Handoff\n" + grid("| 提交 |", "| — |", "| — |") + "#### 其他\n" + grid("| 提交 |", "| — |") + "## 交接\n# 其他\n" + grid("| 提交 |", "| — |"), configName: `{"progress_max_handoff_rows":2}`}, ""},
		{"交接记录 0 即不限", files{progress: "## 交接\n" + grid("| 提交 |", "| — |"), configName: `{"progress_max_handoff_rows":0}`}, ""},
		{"没有 git 就不核对提交", files{progress: grid("| 提交 |", "| abcdef1 |")}, ""},

		{"任务单已归档", task(status + "`[已归档]`"), "archived-task docs/tasks/a.md"},
		{"任务单已归档，没有标签", task("状态：`历史归档`，曾经现行"), "archived-task docs/tasks/a.md"},
		{"任务单仍现行", task(status + "[现行] 已归档过一次"), ""},
		{"任务单先说现行", task("状态：活跃，下周 Archived"), ""},
		{"任务单标签里又说现行", task(status + "[现行 · 部分已归档]"), ""},
		{"任务单已合入不算归档", task(status + "[已合入]"), ""},
		{"任务单只看首个状态行", task("状态：进行中\n状态：已归档"), ""},
		{"状态写在 15 行之后不算", task(strings.Repeat("\n", 15) + "状态：已归档"), ""},
		{"状态正好在第 15 行", task(strings.Repeat("\n", 14) + "状态：已归档"), "archived-task docs/tasks/a.md"},
		{"增量 Spec 已合入", spec(status + "`[Merged v1]`"), "merged-spec docs/specs/a.md"},
		{"增量 Spec 已合入，没有标签", spec("状态：已合入 v1（现行）"), "merged-spec docs/specs/a.md"},
		{"增量 Spec 仍现行", spec(status + "[增量现行] 上一版已合入"), ""},
		{"增量 Spec 标签里又说现行", spec(status + "[增量现行 · 已合入一半]"), ""},
		{"Spec 已归档不算合入", spec(status + "[已归档]"), ""},
		{"Spec 索引不看状态与链接", files{"docs/specs/README.md": status + "[增量 · 已合入]\n[a](a.md)", "docs/specs/a.md": ""}, ""},
		{"生命周期关闭检查", files{"docs/tasks/a.md": status + "[已归档]\n[b](b.md)", "docs/tasks/b.md": "", "docs/specs/a.md": status + "[已合入]", configName: `{"check_archive_placement":false}`}, "sibling-link docs/tasks/a.md:2"},
		{"同级链接关闭检查", files{"docs/tasks/a.md": status + "[已归档]\n[b](b.md)", "docs/tasks/b.md": "", configName: `{"check_migratable_relative_links":false}`}, "archived-task docs/tasks/a.md"},

		{"任务单里的同级链接", files{"docs/tasks/b.md": "", "docs/tasks/a.md": "[a](b.md) [b](././b.md#x)\n[c](<%62.md>?x) [d](%62.md)\n[e](../tasks/b.md) [f](x/../b.md) `[g](b.md)` [h](#b.md) [i](x:b.md) [j](b.png)\n[![k](b.md)](../tasks/b.md)\n```\n[l](b.md)\n```\n[m](.//b.md) [n](?b.md)", "docs/tasks/b.png": ""},
			"broken-link docs/tasks/a.md:2\nsibling-link docs/tasks/a.md:1\nsibling-link docs/tasks/a.md:1\nsibling-link docs/tasks/a.md:2"},
		{"增量 Spec 里的同级链接", files{"docs/specs/b.md": "", "docs/specs/a.md": status + "[Delta]\n[b](b.md)"}, "sibling-link docs/specs/a.md:2"},
		{"增量 Spec 没有标签", files{"docs/specs/b.md": "", "docs/specs/a.md": "状态：`增量`\n[b](b.md)"}, "sibling-link docs/specs/a.md:2"},
		{"基线 Spec 可以写同级链接", files{"docs/specs/b.md": "[a](a.md)", "docs/specs/a.md": status + "[现行] 含增量\n[b](b.md)"}, ""},

		{"想法编号与状态", files{ideas: grid("| 编号 | 想法 | 状态 |", "| IDEA-001 | a | inbox |", "| `idea-001` | b | **Go** |", "| **IDEA-2** | c | done |", "| IDEA-３ | d |", "| IDEA-x | e | done |", "| xIDEA-4 | f | done |", "| İDEA-5 | g | `parked` |")}, "idea-duplicate docs/IDEAS.md:4\nidea-status docs/IDEAS.md:5\nidea-status docs/IDEAS.md:6"},
		{"想法跨表格判重", files{ideas: grid("| 编号 | Status |", "| IDEA-1 | go |") + "\n" + grid("| 编号 | 状态 |", "| IDEA-1 | go |") + "\n" + grid("| 编号 | 去向 |", "| IDEA-1 | no |")}, "idea-duplicate docs/IDEAS.md:7"},
		{"想法的编号写在状态列里", files{ideas: grid("| 编号与状态 | 想法 |", "| IDEA-1 | a |")}, "idea-status docs/IDEAS.md:3"},
		{"想法状态可调", files{ideas: grid("| 编号 | 状态 |", "| IDEA-1 | 待定 |", "| IDEA-2 | go |", "| IDEA-3 | σάς |"), configName: `{"ideas_allowed_statuses":[" 待定 ","ΣΆΣ",""]}`}, "idea-status docs/IDEAS.md:4"},
		{"想法状态清空即不查", files{ideas: grid("| 编号 | 状态 |", "| IDEA-1 | x |", "| IDEA-1 | x |"), configName: `{"ideas_allowed_statuses":[" "]}`}, ""},

		{"索引与文档的状态一致", with(files{adr: "", "docs/specs/a.md": status + "[历史归档]", "docs/specs/b.md": status + "[现行]", "docs/TREE.md": tree("| `docs/adr/0001-a.md` | Accepted |", "| `docs/adr/0002-b.md` | 已被 0009 取代 |", "| `docs/specs/a.md` | 已归档 |", "| `docs/specs/b.md` | 现行 |") + "`" + configName + "`", configName: `{"check_adr_index_sync":false}`}), ""},
		{"索引与文档的状态两头不一致", with(files{adr: "", "docs/specs/a.md": status + "[历史归档]", "docs/specs/b.md": status + "[现行]", "docs/TREE.md": tree("| `docs/adr/0001-a.md` | 已取代 |", "| ` docs/adr/0002-b.md ` | Accepted |", "| `docs/specs/a.md` 与 `docs/specs/b.md` | 现行 |", "| `docs/specs/b.md` | 已合入 |") + "`" + configName + "`", configName: `{"check_adr_index_sync":false}`}),
			"tree-status docs/TREE.md:6\ntree-status docs/TREE.md:7\ntree-status docs/TREE.md:8\ntree-status docs/TREE.md:9"},
		{"索引里不比状态的行", files{adr: "", "docs/specs/README.md": "", "docs/specs/a.md": "", "docs/tasks/a.md": "", "docs/adr/a.txt": "", "docs/TREE.md": "`docs/adr/` `docs/specs/` `docs/tasks/`\n" + base + "\n" + grid("| 路径 | 摘要 | 状态 |", "| `docs/adr/README.md` `docs/specs/README.md` `docs/tasks/a.md` `docs/adr/a.txt` | x | 历史归档 |", "| `docs/specs/a.md` | x |", "| 说明 | `docs/specs/a.md` | 历史归档 |") + "\n" + grid("| 路径 | 说明 |", "| `docs/specs/a.md` | 历史归档 |")}, ""},
		{"索引的状态与路径写在同一列", files{"docs/specs/a.md": "", "docs/TREE.md": base + grid("| 路径与状态 | 摘要 |", "| `docs/specs/a.md` 历史归档 | x |")}, "tree-status docs/TREE.md:4"},
		{"索引状态关闭检查", files{"docs/specs/a.md": "", "docs/TREE.md": base + "`" + configName + "`\n" + grid("| 路径 | 状态 |", "| `docs/specs/a.md` | 已归档 |"), configName: `{"check_tree_status_sync":false}`}, ""},
		{"软链目录里的文档不比状态", files{"docs/specs/ln": "->../../other", "other/a.md": "", "docs/PROGRESS.md": "->../other/p.md", "other/p.md": "TBD", "docs/TREE.md": base + "`docs/PROGRESS.md`\n" + grid("| 路径 | 状态 |", "| `docs/specs/ln/a.md` | 已归档 |")}, "placeholder docs/PROGRESS.md:1"},
	}
}

// commitsRepo 是有两次提交的仓库，看板里写着各种像提交的内容；另返回首个提交与检查应得的结果。
func commitsRepo(t *testing.T) (dir, sha, want string) {
	t.Helper()
	dir = gitRepo(t, files{"docs/PROGRESS.md": ""})
	sha = commitAll(t, dir)
	blob, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD:README.md").Output()
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir+"/docs/PROGRESS.md", "先看 `git show 0000000:a.md`，再看 `GIT  show ABCDEF1:a.md`\n"+ // 1
		"xgit show 1111111:a 中git show 1111111:a git show 1111111 正文 1111111 `git show "+sha[:7]+":a.md`\n"+
		"git show 2222221:a git show 2222222:b\n\n"+
		grid("| 1111111 | 提交 |", // 5
			"| 1111111 | `"+sha+"` ["+sha[:9]+"](https://x/1111111) [**"+sha[:8]+"**](<#1111111>) |",
			"| x | 0000000 与 3333333、3333333；#1111111 20261227 111111 g1111111 1111111x AAAAAAA "+strings.Repeat("1", 41)+" |", // 8
			"| x | "+strings.TrimSpace(string(blob))+" 20261327 |",
			"| x |",
			"| x | 5555555 |")+
		"\n"+grid("| Commit | 事项 |", "| 4444444 | 1111111 |")+ // 13
		"\n"+grid("| 事项 |", "| 1111111 |"))
	commitAll(t, dir)
	const at = "unknown-commit docs/PROGRESS.md:"
	return dir, sha, strings.Join([]string{at + "1", at + "1", at + "11", at + "15", at + "3", at + "3", at + "8", at + "9", at + "9"}, "\n")
}

// commitAll 提交全部改动，返回完整的 SHA。
func commitAll(t *testing.T, dir string) string {
	t.Helper()
	runGit(t, dir, "add", "-Af", ".")
	runGit(t, dir, "-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "x")
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// 看板里写下的提交都要在本仓库里，每个只在首次出现处报告；浅克隆里没有早先的提交，不核对。
func TestCommits(t *testing.T) {
	dir, sha, want := commitsRepo(t)
	if got := brief(check(t, dir)); got != want {
		t.Errorf("得到:\n%s\n应为:\n%s", got, want)
	}
	shallow := filepath.Dir(dir) + "/shallow"
	runGit(t, dir, "clone", "-q", "--depth=1", "file://"+dir, shallow)
	if got := brief(check(t, shallow)); got != "" {
		t.Errorf("浅克隆: 得到:\n%s", got)
	}
	t.Run("别的仓库里的提交不算", func(t *testing.T) {
		alien := gitRepo(t, files{"docs/PROGRESS.md": "git show " + sha + ":a"})
		t.Setenv("GIT_ALTERNATE_OBJECT_DIRECTORIES", dir+"/.git/objects")
		t.Setenv("GIT_OBJECT_DIRECTORY", dir+"/.git/objects")
		if got := brief(check(t, alien)); got != "unknown-commit docs/PROGRESS.md:1" {
			t.Errorf("得到:\n%s", got)
		}
	})
	put(t, dir+"/"+configName, `{"progress_verify_handoff_shas":false}`)
	if got := brief(check(t, dir)); got != "tree-unlisted "+configName {
		t.Errorf("关闭核对: 得到:\n%s", got)
	}
}

// 提交查不了只提醒，不能当成都不存在，也不能当成都没问题。
func TestCommitsCannotBeChecked(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir, _, _ := commitsRepo(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake := func(body string) {
		t.Helper()
		os.Remove(bin + "/asked")
		if err := os.WriteFile(bin+"/git", []byte("#!/bin/sh\ncase \"$*\" in *cat-file*) : > "+bin+"/asked ;; esac\ncase \"$*\" in "+body+" *) exec "+real+" \"$@\" ;; esac\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	asked := func() bool { _, err := os.Stat(bin + "/asked"); return err == nil } // 查过提交
	for body, say := range map[string]string{
		"*cat-file*) echo x commit 1 ;;":               "只得到 1 条结果",
		"*cat-file*) ;;":                               "只得到 0 条结果",
		"*cat-file*) echo 坏了 >&2; exit 128 ;;":         "坏了",
		"*rev-parse*) echo 坏了 >&2; exit 128 ;;":        "坏了",
		"*rev-parse*) exit 128 ;;":                     "exit status 128",
		"*rev-parse*) ;;":                              "得到 []",
		"*rev-parse*) echo ;;":                         `得到 [""]`,
		"*rev-parse*) echo false; echo false ;;":       `得到 ["false" "false"]`,
		"*rev-parse*) echo false; echo ;;":             `得到 ["false" ""]`,
		"*rev-parse*) echo --is-shallow-repository ;;": `得到 ["--is-shallow-repository"]`, // 太旧的 git 会原样返回
	} {
		fake(body)
		if r := check(t, dir); brief(r) != "警告 git-unavailable .git" || !strings.Contains(r.Warnings[0].Message, say) {
			t.Errorf("%s: 得到 %+v", body, r)
		}
		if asked() != strings.Contains(body, "cat-file") {
			t.Errorf("%s: 不知道是不是浅克隆时不该查提交", body)
		}
	}
	// Windows 上每行以 \r\n 结尾
	fake(`*rev-parse*) printf 'true\r\n' ;;`)
	if got := brief(check(t, dir)); got != "" || asked() {
		t.Errorf("浅克隆: 查了提交 %v，得到:\n%s", asked(), got)
	}
	fake(`*rev-parse*) printf 'false\r\n' ;; *cat-file*) while read -r l; do printf 'x commit 1\r\n'; done ;;`)
	if got := brief(check(t, dir)); got != "" || !asked() {
		t.Errorf("不是浅克隆: 查了提交 %v，得到:\n%s", asked(), got)
	}
	os.Rename(dir+"/.git", dir+"/../old.git")
	fake("*) echo 坏了 >&2; exit 128 ;;")
	if got := brief(check(t, dir)); got != "" || asked() {
		t.Errorf("没有 .git: 查了提交 %v，得到:\n%s", asked(), got)
	}
}
