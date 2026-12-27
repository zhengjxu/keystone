package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// contractRepo 新建一个符合文档契约的仓库，再按 files 增改；值以 -> 开头是软链。
func contractRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir += "/repo"
	all := map[string]string{"AGENTS.md": "# A\n", "README.md": "# R\n", "CLAUDE.md": "->AGENTS.md", "GEMINI.md": "->AGENTS.md",
		"docs/TREE.md": "`AGENTS.md` `README.md` `CLAUDE.md` `GEMINI.md` `docs/TREE.md` `docs/CORE.md` `.docguard.json`\n", "docs/CORE.md": "", ".docguard.json": "{}"}
	maps.Copy(all, files)
	for name, text := range all {
		if target, isLink := strings.CutPrefix(text, "->"); isLink {
			link(t, target, filepath.Join(mkdir(t, filepath.Dir(dir+"/"+name)), filepath.Base(name)))
		} else {
			put(t, dir+"/"+name, text)
		}
	}
	return dir
}

// call 运行一次 check，返回退出码与两路输出。
func call(ctx context.Context, stdin io.Reader, args ...string) (code int, stdout, stderr string) {
	var out, errs strings.Builder
	code = run(ctx, append([]string{"check"}, args...), stdin, &out, &errs)
	return code, out.String(), errs.String()
}

func TestCheckOutput(t *testing.T) {
	dir := contractRepo(t, map[string]string{"docs/CORE.md": "a\n[a](no.md)\n", "notes.txt": "", ".docguard.json": `{"agents_max_lines":1}`})
	code, stdout, stderr := call(t.Context(), nil, "--repo", dir)
	for _, want := range []string{"WARN: [budget] AGENTS.md ", "FAIL: " + dir + " 有 2 处违规：\n  1. [root-file] notes.txt ", "\n  2. [broken-link] docs/CORE.md:2 链接 no.md "} {
		if !strings.Contains(stderr, want) {
			t.Errorf("缺少 %q，得到:\n%s", want, stderr)
		}
	}
	if code != exitFailure || stdout != "" {
		t.Errorf("有违规: 退出码 %d，标准输出 %q", code, stdout)
	}

	dir = contractRepo(t, map[string]string{".docguard.json": `{"agents_max_lines":1}`})
	code, stdout, stderr = call(t.Context(), nil, "--repo", dir)
	if code != exitOK || stdout != "PASS: "+dir+" 符合文档契约\n" || !strings.HasPrefix(stderr, "WARN: [budget] AGENTS.md ") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("只有提醒: 退出码 %d\n%s%s", code, stdout, stderr)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, stdout, stderr = call(ctx, nil, "--repo", dir); code != exitFailure || stdout != "" || !strings.Contains(stderr, "检查没能完成") {
		t.Errorf("没能完成: 退出码 %d\n%s%s", code, stdout, stderr)
	}
}

// 没给 --repo 时向上找含有 .git 的目录，给了就用它，哪怕是 “.”。
func TestCheckFindsRepo(t *testing.T) {
	dir := contractRepo(t, map[string]string{".git": "->none", "docs/tasks/x": "", "other/x": "", "jump": "->docs/tasks"})
	plain := contractRepo(t, nil)
	for _, c := range []struct{ cwd, repo, want string }{
		{dir + "/docs/tasks", "", dir}, {dir, "", dir}, {plain, "", plain}, // .git 只要在就算，是什么都行
		{plain, dir, dir}, {dir, ".", dir}, {plain, dir + "/jump/../..", dir},
		{dir + "/docs", ".", dir + "/docs"}, {plain, dir + "/other", dir + "/other"}, {plain + "/docs", "", plain + "/docs"},
	} {
		t.Chdir(c.cwd)
		var args []string
		if c.repo != "" {
			args = []string{"--repo", c.repo}
		}
		_, stdout, stderr := call(t.Context(), nil, args...)
		if !strings.Contains(stdout+stderr, ": "+c.want+" ") {
			t.Errorf("在 %s 检查 %q，应查 %s，得到:\n%s%s", c.cwd, c.repo, c.want, stdout, stderr)
		}
	}
	for start, want := range map[string]string{dir + "/no/such": dir, dir + "/AGENTS.md": dir, dir + "/jump": dir, plain + "/no": plain + "/no", dir + "/no/..": dir + "/no/.."} {
		if got := findRepo(start); got != want {
			t.Errorf("从 %s 找到 %s，应为 %s", start, got, want)
		}
	}
}

// Stop Hook 只在有违规或配置有误时拦截，其余一律放行；不论怎样都退出 0，标准输出恰好一行 JSON。
func TestHook(t *testing.T) {
	const antigravity, claude = "antigravity-stop", "claude-stop"
	good := contractRepo(t, map[string]string{".git/x": "", "docs/tasks/x": ""})
	bad := contractRepo(t, map[string]string{".git/x": "", "docs/tasks/x": "", "docs/CORE.md": "[a](no&<x>.md)"})
	broken := contractRepo(t, map[string]string{".docguard.json": `{"nope":1}`})
	t.Chdir(bad + "/docs")
	at := func(dir string) string { return fmt.Sprintf(`{"cwd":%q}`, dir) }
	for _, c := range []struct {
		kind, event string
		args        []string
		reason      string // 为空即放行
		warn        string
	}{
		{antigravity, "", nil, "docs/CORE.md:1", ""}, {claude, "", nil, "docs/CORE.md:1", ""},
		{claude, at(good), nil, "", ""}, {antigravity, at(good + "/docs/tasks"), nil, "", ""},
		{antigravity, `{"workspacePaths":["` + good + `","` + bad + `"]}`, nil, "", ""}, {antigravity, `{"cwd":"","workspacePaths":["` + good + `"]}`, nil, "", ""},
		{antigravity, `{"cwd":"` + good + `","workspacePaths":["` + bad + `"]}`, nil, "", ""}, {antigravity, `{"cwd":1,"workspacePaths":[1]}`, nil, "docs/CORE.md:1", ""},
		{claude, `{"cwd":"../docs","workspacePaths":[]}`, nil, "docs/CORE.md:1", ""}, {claude, `{"CWD":"` + good + `"}`, nil, "docs/CORE.md:1", ""},
		{claude, at(bad), []string{"--repo", good}, "", ""}, {claude, at(good), []string{"--repo", bad}, "docs/CORE.md:1", ""},
		{claude, at(good), []string{"--repo", "."}, "docs/TREE.md", ""}, // 不向上找，docs 本身不是合格的仓库

		// 已经拦过一次，或不是自己要停下的
		{antigravity, `{"continuationActive":true}`, nil, "", ""}, {antigravity, `{"continuationActive":1}`, nil, "", ""},
		{antigravity, `{"continuationActive":false,"terminationReason":""}`, nil, "docs/CORE.md:1", ""}, {antigravity, `{"continuationActive":0,"terminationReason":null}`, nil, "docs/CORE.md:1", ""},
		{antigravity, `{"terminationReason":"USER_CANCEL"}`, nil, "", ""}, {antigravity, `{"terminationReason":"NO_TOOL_CALL"}`, nil, "docs/CORE.md:1", ""},
		{antigravity, `{"stop_hook_active":true}`, nil, "docs/CORE.md:1", ""},
		{claude, `{"stop_hook_active":true}`, nil, "", ""}, {claude, `{"stop_hook_active":false}`, nil, "docs/CORE.md:1", ""},
		{claude, `{"continuationActive":true,"terminationReason":"X"}`, nil, "docs/CORE.md:1", ""},

		// 看不懂的事件当作没有
		{claude, " \n", nil, "docs/CORE.md:1", ""}, {claude, "null", nil, "docs/CORE.md:1", ""}, {claude, `["stop_hook_active"]`, nil, "docs/CORE.md:1", ""},
		{claude, `{"stop_hook_active":true} x`, nil, "docs/CORE.md:1", ""}, {claude, `{"stop_hook_active":true`, nil, "docs/CORE.md:1", ""},

		{claude, at(broken), nil, "nope", ""}, {antigravity, at(good), []string{"--config", good + "/no.json"}, "no.json", ""},
		{claude, at(good + "/no/such"), nil, "", ""}, // 目录刚被删掉，仍找得到上级的仓库
		{claude, at("/no/such"), nil, "", "无法打开仓库目录"}, {claude, "", []string{"--repo", good + "/AGENTS.md"}, "", "无法打开仓库目录"},
	} {
		code, stdout, stderr := call(t.Context(), strings.NewReader(c.event), append(c.args, "--hook", c.kind)...)
		var reply map[string]string
		if err := json.Unmarshal([]byte(stdout), &reply); err != nil || code != exitOK || strings.Count(stdout, "\n") != 1 {
			t.Errorf("%s %s %v: 退出码 %d，输出 %q", c.kind, c.event, c.args, code, stdout)
			continue
		}
		want := map[string]string{antigravity: "continue", claude: "block"}[c.kind]
		if c.reason == "" {
			want = ""
		}
		if reply["decision"] != want || !strings.Contains(reply["reason"], c.reason) || want == "" && stdout != "{}\n" || want != "" && !strings.Contains(reply["reason"], "context-infra check") {
			t.Errorf("%s %s %v: 应为 %q，理由含 %q，得到 %q", c.kind, c.event, c.args, want, c.reason, stdout)
		}
		if c.warn == "" && stderr != "" || !strings.Contains(stderr, c.warn) {
			t.Errorf("%s %s %v: 标准错误应含 %q，得到 %q", c.kind, c.event, c.args, c.warn, stderr)
		}
	}
	if _, stdout, _ := call(t.Context(), strings.NewReader(""), "--hook", claude); !strings.Contains(stdout, "no&<x>.md") {
		t.Errorf("不该转义 HTML 字符: %s", stdout)
	}
	t.Setenv("SKIP_DOC_GUARDS", "0")
	if _, stdout, _ := call(t.Context(), strings.NewReader(""), "--hook", claude); stdout == "{}\n" {
		t.Error("SKIP_DOC_GUARDS 只有为 1 时才放行")
	}
	t.Setenv("SKIP_DOC_GUARDS", "1")
	if _, stdout, stderr := call(t.Context(), strings.NewReader(""), "--hook", claude); stdout != "{}\n" || stderr != "" {
		t.Errorf("SKIP_DOC_GUARDS=1 应放行: %s%s", stdout, stderr)
	}
}

// 违规太多时只列前 10 条，并说明还有几条。
func TestHookListsTen(t *testing.T) {
	for n, rest := range map[int]string{10: "", 13: "还有 3 处"} {
		dir := contractRepo(t, map[string]string{"docs/CORE.md": strings.Repeat("[a](no.md)\n", n)})
		_, stdout, _ := call(t.Context(), strings.NewReader(""), "--hook", "claude-stop", "--repo", dir)
		if strings.Count(stdout, "[broken-link]") != 10 || !strings.Contains(stdout, fmt.Sprintf("发现 %d 处", n)) || !strings.Contains(stdout, rest) || rest == "" && strings.Contains(stdout, "还有") {
			t.Errorf("%d 处违规: 得到 %s", n, stdout)
		}
	}
}

// 配置读不了是系统故障：命令行退出 1，Hook 放行；配置写错了则分别退出 2、拦截。
func TestUnreadableConfig(t *testing.T) {
	dir := contractRepo(t, nil)
	faults := [][]string{{"--config", strings.Repeat("x", 300)}} // 名字太长，系统拒绝；与是不是 root 无关
	if os.Getuid() > 0 {
		if err := os.Chmod(dir+"/.docguard.json", 0); err != nil {
			t.Fatal(err)
		}
		faults = append(faults, nil)
	}
	for _, args := range faults {
		args = append(args, "--repo", dir)
		if code, stdout, stderr := call(t.Context(), nil, args...); code != exitFailure || stdout != "" || !strings.Contains(stderr, "无法读取配置文件") {
			t.Errorf("%.40q: 退出码 %d，输出 %s%s", args, code, stdout, stderr)
		}
		for _, kind := range []string{"antigravity-stop", "claude-stop"} {
			if code, stdout, stderr := call(t.Context(), strings.NewReader(""), append(args, "--hook", kind)...); code != exitOK || stdout != "{}\n" || !strings.HasPrefix(stderr, "WARN: ") || !strings.Contains(stderr, "无法读取配置文件") {
				t.Errorf("%s %.40q: 退出码 %d，输出 %s%s", kind, args, code, stdout, stderr)
			}
		}
	}
}

// panicking 让检查在内部崩溃。
type panicking struct{ context.Context }

func (panicking) Err() error { panic("坏了") }

// 检查自己出错、标准输入不结束时都不能拦住或卡住 Agent。
func TestHookFailsOpen(t *testing.T) {
	dir := contractRepo(t, map[string]string{"docs/CORE.md": "[a](no.md)"})
	code, stdout, stderr := call(panicking{t.Context()}, strings.NewReader(""), "--hook", "claude-stop", "--repo", dir)
	if code != exitOK || stdout != "{}\n" || !strings.HasPrefix(stderr, "WARN: ") || !strings.Contains(stderr, "坏了") {
		t.Errorf("内部崩溃: 退出码 %d，输出 %s%s", code, stdout, stderr)
	}

	for _, kind := range []string{"antigravity-stop", "claude-stop"} {
		event := io.MultiReader(strings.NewReader(`{"stop_hook_`), iotest.ErrReader(errors.New("断了")))
		if code, stdout, stderr = call(t.Context(), event, "--hook", kind, "--repo", dir); code != exitOK || stdout != "{}\n" || !strings.HasPrefix(stderr, "WARN: ") || !strings.Contains(stderr, "断了") {
			t.Errorf("%s 读事件出错: 退出码 %d，输出 %s%s", kind, code, stdout, stderr)
		}
	}

	broken := contractRepo(t, map[string]string{".docguard.json": `{"nope":1}`})
	open, hold := io.Pipe() // 一直不关
	defer hold.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if code, stdout, stderr = call(ctx, open, "--hook", "claude-stop", "--repo", broken); code != exitOK || stdout != "{}\n" || !strings.HasPrefix(stderr, "WARN: ") {
		t.Errorf("还没读到事件就取消了: 退出码 %d，输出 %s%s", code, stdout, stderr)
	}

	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("没有伪终端: %v", err)
	}
	defer tty.Close()
	ctx, cancel = context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, stdout, _ = call(ctx, tty, "--hook", "claude-stop", "--repo", dir); !strings.Contains(stdout, "docs/CORE.md:1") {
		t.Errorf("标准输入是终端时不该等它，得到 %s", stdout)
	}
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if _, stdout, _ = call(t.Context(), closed, "--hook", "claude-stop", "--repo", dir); !strings.Contains(stdout, "docs/CORE.md:1") {
		t.Errorf("标准输入已关闭时当作没有事件，得到 %s", stdout)
	}
}
