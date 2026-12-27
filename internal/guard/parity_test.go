package guard

import (
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const baseline = "../../scripts/check-docs-and-layout.py"

// says 把基线脚本的每种文案对应到规则：首个分组是路径，第二个是行号。
var says = []struct {
	rule string
	re   *regexp.Regexp
}{
	{"harness", regexp.MustCompile("^Missing root `(AGENTS\\.md)`")},
	{"harness", regexp.MustCompile("^`([^`]+)` (?:must be a symlink|points to)")},
	{"root-file", regexp.MustCompile("^Unexpected root file `(.+?)`\\. Move")},
	{"root-dir", regexp.MustCompile("^Unexpected root directory `.+?` in `(.+?)`\\. Update")},
	{"root-dir", regexp.MustCompile("^Unexpected root directory `([^`]+?)/`\\. Update")},
	{"docs-space", regexp.MustCompile("^Whitespace in `docs/` path `(.+?)`\\. Rename")},
	{"docs-depth", regexp.MustCompile("^`docs/` max depth.*?: `(.+?)` exceeds")},
	{"docs-root-file", regexp.MustCompile("^Unexpected file directly under `docs/`: `(.+?)`\\. Only")},
	{"docs-subdir", regexp.MustCompile("^Unexpected `docs/` subdirectory `.+?` in `(.+?)`\\. \n?Use")},
	{"tracked-secret", regexp.MustCompile("^Forbidden secret/local file tracked in git: `(.+?)`\\. Remove")},
	{"tracked-artifact", regexp.MustCompile("^Forbidden scratch/runtime artifact tracked in git: `(.+?)`\\. Remove")},
	{"tracked-lock", regexp.MustCompile("^Forbidden runtime lock file tracked in git: `(.+?)`\\. Remove")},
	{"tree-missing", regexp.MustCompile("^Missing `(docs/TREE\\.md)`")},
	{"tree-stale", regexp.MustCompile("^Stale entry in `docs/TREE\\.md`: `(.+?)` does")},
	{"tree-unlisted", regexp.MustCompile("^Missing from `docs/TREE\\.md` index: `(.+?)`\\. Register")},
	{"tree-unlisted-dir", regexp.MustCompile("^Missing directory in `docs/TREE\\.md` index: `(.+?)/`\\. Update")},
	{"encoding", regexp.MustCompile("^Non-UTF-8 markdown file: `(.+?)`\\.$")},
	{"broken-link", regexp.MustCompile("^Broken relative markdown link in `(.+?):(\\d+)` ->")},
	{"banned-pattern", regexp.MustCompile("^`([^`]+)` matches banned active pattern")},
	{"budget", regexp.MustCompile("^`([^`:]+)` (?:has \\d+ lines|is \\d+ bytes) \\(max")},
	{"budget", regexp.MustCompile("^`([^`]+)` is at \\d+% of budget")},
	{"readme-link", regexp.MustCompile("^`(README\\.md):(\\d+)` links directly")},
	{"line-bytes", regexp.MustCompile("^`([^`]+):(\\d+)` is \\d+ bytes \\(max")},
	{"contracts-code", regexp.MustCompile("^`([^`]+):(\\d+)` copy-pastes")},
	{"contracts-heading", regexp.MustCompile("^`([^`]+):(\\d+)` contains retired")},
	{"adr-size", regexp.MustCompile("^Active ADR `(.+?)` is")},
	{"active-specs", regexp.MustCompile("^`(docs/specs)/` has \\d+ active specs")},
	{"adr-duplicate", regexp.MustCompile("^Duplicate ADR entry in `(docs/adr/README\\.md):(\\d+)` for")},
	{"adr-unlisted", regexp.MustCompile("^ADR `(.+?)` is missing from")},
	{"adr-status", regexp.MustCompile("^`.+?` is marked Superseded/archived in its header, but `(docs/adr/README\\.md):(\\d+)` shows")},
	{"adr-status", regexp.MustCompile("^`(docs/adr/README\\.md):(\\d+)` marks")},
	{"placeholder", regexp.MustCompile("^`(docs/PROGRESS\\.md):(\\d+)` (?:table cell )?contains unresolved placeholder")},
	{"handoff-rows", regexp.MustCompile("^`(docs/PROGRESS\\.md)` handoff log table has")},
	{"unknown-commit", regexp.MustCompile("^`(docs/PROGRESS\\.md):(\\d+)` references unknown git commit")},
	{"archived-task", regexp.MustCompile("^Archived task `(.+?)` is still")},
	{"merged-spec", regexp.MustCompile("^Merged delta spec `(.+?)` is still")},
	{"sibling-link", regexp.MustCompile("^`([^`]+):(\\d+)` uses bare sibling link")},
	{"idea-duplicate", regexp.MustCompile("^`(docs/IDEAS\\.md):(\\d+)` duplicates idea ID")},
	{"idea-status", regexp.MustCompile("^`(docs/IDEAS\\.md):(\\d+)` has invalid status")},
	{"tree-status", regexp.MustCompile("^`(docs/TREE\\.md):(\\d+)` (?:lists archived/superseded doc|marks active doc)")},
}

// 脚本逐条输出“  1. 文案”与“WARN: 文案”，文案自己也可能换行。
var sayRe = regexp.MustCompile(`(?m)^(?:WARN: |FAIL: |PASS: |  \d+\. )`)

var errCrashed = errors.New("基线脚本自己出错")

// python 用解释器 exe 运行基线脚本检查 dir，返回同样写法的结果。脚本没能查完时返回 errCrashed，文案认不出来时返回别的错误。
func python(exe, dir string) (Report, error) {
	out, err := exec.Command(exe, "-B", baseline, "--repo", dir).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) || strings.Contains(string(out), "Traceback") {
		return Report{}, fmt.Errorf("%w: %s", errCrashed, out)
	}
	var r Report
	marks := sayRe.FindAllIndex(out, -1)
	for i, at := range marks {
		end := len(out)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		mark, text := string(out[at[0]:at[1]]), strings.TrimSuffix(string(out[at[1]:end]), "\n")
		if mark == "FAIL: " || mark == "PASS: " {
			continue
		}
		var hits []Finding
		for _, s := range says {
			if m := s.re.FindStringSubmatch(text); m != nil {
				f := Finding{Rule: s.rule, Path: m[1], Message: text}
				if len(m) > 2 {
					f.Line, _ = strconv.Atoi(m[2])
				}
				hits = append(hits, f)
			}
		}
		if len(hits) != 1 {
			return r, errors.New("应恰好对应一条规则: " + text)
		}
		if mark == "WARN: " {
			r.Warnings = append(r.Warnings, hits...)
		} else {
			r.Errors = append(r.Errors, hits...)
		}
	}
	if marks == nil {
		return r, errors.New("看不懂的输出: " + string(out))
	}
	return r, nil
}

const (
	crashes = "出错，没有结果"
	varies  = "随 Python 版本而变，不比较"
)

// deviations 是有意与基线脚本不同的仓库，值是基线脚本的结果，本包的结果见各用例。理由见 Spec §2.2 与 §4。
var deviations = map[string]string{
	// 没有状态列的表格也算登记
	"ADR 表没有状态列也算登记": "adr-unlisted docs/adr/0001-a.md\nadr-unlisted docs/adr/0002-b.md",
	"ADR 以有状态列的表格为准": "adr-status docs/adr/README.md:8\nadr-unlisted docs/adr/0002-b.md",
	// 不进入软链目录
	"docs 是软链时不进入":         "docs-root-file docs/extra.md\nroot-file docs\ntree-unlisted docs/extra.md",
	"源码目录里的软链只登记自己":        "root-file lib\ntree-unlisted-dir Sources/A/Child\ntree-unlisted-dir lib\ntree-unlisted-dir lib/Child\ntree-unlisted-dir src/B",
	"逐个登记的目录是软链时不进入":       "root-file Resources\nroot-file scripts\ntree-unlisted Resources/sub/a.sh\ntree-unlisted scripts/sub/a.sh",
	"逐个登记的目录经过软链或越出仓库时不进入": "root-dir ../out/x.md\nroot-dir Resources/sub/a.sh\nroot-file Resources",
	"软链目录里的文档不比状态":         "placeholder docs/PROGRESS.md:1\ntree-status docs/TREE.md:5",
	// 不读仓外的文件，结果也不受它们影响
	"AGENTS.md 通到仓外":      "harness AGENTS.md\ntree-stale AGENTS.md\ntree-stale CLAUDE.md\ntree-stale GEMINI.md",
	"登记不能越出仓库":            "tree-stale docs/../../gone.md",
	"登记通到仓外的软链，只看软链在不在":   "tree-stale scripts/b\ntree-stale scripts/c",
	"经过仓外的目录再退回来，不算仓内的文件": "tree-stale src/out/../main.go",
	"绝对路径的软链指向仓内也不读":      "",
	"软链通到仓外":              "",
	"软链通到仓外，那里没有文件也一样报":   "tree-stale README.md\ntree-stale docs/ui/a.png\ntree-stale docs/ui/b.png\ntree-stale docs/ui/c.png\ntree-stale docs/ui/d.png",
	// 读不了的只报告，其余照查
	"TREE.md 通到仓外":          crashes,
	"TREE.md 不是 UTF-8 只报一次": crashes,
	"悬空的文档软链":               crashes,
	"编码过的链接":                crashes,
	"软链把文件当目录走就不通":          crashes,
	// 该查的文档不是 UTF-8 就报告，哪怕所在目录配成不受管
	"ADR 目录配成不受管，读不了时仍报告": "",
	// 软链成环即不存在
	"绕圈的软链":      varies,
	"绕圈的软链后接 ..": varies,
}

// 与基线脚本逐条对拍：规则、路径、行号与条数都相同，deviations 除外；两边都不改动仓库。
func TestPythonParity(t *testing.T) {
	exe, err := exec.Command("python3", "-c", "import sys; print(sys.executable)").Output() // 直接用解释器，pyenv 的垫片每次要多花 0.2 秒
	if errors.Is(err, exec.ErrNotFound) {
		t.Skip("没有 python3，无法与基线脚本对拍")
	} else if err != nil {
		t.Fatal(err)
	}
	repos := map[string]string{}
	add := func(name, dir string) {
		if repos[name] != "" {
			t.Fatalf("仓库重名: %s", name)
		}
		repos[name] = dir
	}
	for _, c := range slices.Concat(baseCases(), syncCases()) {
		add(c.name, repo(t, c.files))
	}
	commits, _, _ := commitsRepo(t)
	add("看板里的提交", commits)
	add("入库的文件与被忽略的目录", gitRepo(t, files{".env": "", "src/a.log": "", "src/run.lock": "", "out/a.lock": "", "tmp/x": "", ".gitignore": "out/\n", configName: `{"allowed_root_dirs":["docs"]}`}))
	ignored := gitRepo(t, files{".env": "", "out/a": "", "tmp/a": "", ".gitignore": "out/\n.env\n", configName: `{"allowed_root_dirs":["docs"]}`})
	runGit(t, ignored, "rm", "-rq", "--cached", ".")
	add("没有入库的文件与被忽略的目录", ignored)

	before := map[string]map[string]string{}
	for name, dir := range repos {
		before[name] = snapshot(t, filepath.Dir(dir))
	}
	theirs, failed := map[string]Report{}, map[string]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for name, dir := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			r, err := python(strings.TrimSpace(string(exe)), dir)
			<-slots
			mu.Lock()
			defer mu.Unlock()
			theirs[name], failed[name] = r, err
		}()
	}
	wg.Wait()

	hit := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(repos)) {
		ours, r, err := brief(check(t, repos[name])), theirs[name], failed[name]
		got := brief(r)
		if errors.Is(err, errCrashed) {
			got = crashes
		} else if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		want, known := deviations[name]
		switch {
		case known && want == ours:
			t.Errorf("%s: 与本包的结果相同，不该列为有意的差异", name)
		case !known:
			want = ours
		}
		if got != want && want != varies {
			t.Errorf("%s: 基线脚本得到:\n%s\n应为:\n%s\n%v", name, got, want, err)
		}
		for _, f := range slices.Concat(r.Errors, r.Warnings) {
			hit[f.Rule] = true
		}
		if after := snapshot(t, filepath.Dir(repos[name])); !maps.Equal(before[name], after) {
			t.Errorf("%s: 检查改动了文件", name)
		}
	}
	for _, s := range says {
		if !hit[s.rule] {
			t.Errorf("没有仓库触发规则 %s", s.rule)
		}
	}
	for name := range deviations {
		if repos[name] == "" {
			t.Errorf("没有名为 %s 的仓库", name)
		}
	}
}
