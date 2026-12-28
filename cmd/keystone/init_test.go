package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"context-infra/internal/model"
	"context-infra/internal/render"
	"context-infra/internal/scaffold"
)

// initialize 运行一次 init，返回退出码与两路输出。
func initialize(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs strings.Builder
	code = run(t.Context(), append([]string{"init"}, args...), nil, &out, &errs)
	return code, out.String(), errs.String()
}

func emptyDir(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return mkdir(t, dir+"/"+name)
}

// 空目录初始化后，一次通过检查并能生成伴生站。
func TestInitThenCheck(t *testing.T) {
	for name, args := range map[string][]string{
		"demo": nil, "我的 项目": {"--version", "v1.2.3"}, "x": {"--name", strings.Repeat("长", 40)}, "已归档的工具": {}, "Changelog 工具": {},
		"R&D": nil, "O'Reilly": nil, "$HOME": nil,
	} {
		dir := emptyDir(t, name)
		args = append(args, "--repo", dir)
		code, stdout, stderr := initialize(t, args...)
		if code != exitOK || stderr != "" || !strings.HasPrefix(stdout, "已创建 15 项：\n  AGENTS.md\n") || strings.Contains(stdout, "已跳过") {
			t.Fatalf("%s: 退出码 %d，输出 %s%s", name, code, stdout, stderr)
		}
		// 末尾的命令贴进 shell 就能用，目录仍是一个参数
		_, hint, _ := strings.Cut(stdout, "再运行：\n")
		cmd := exec.Command("/bin/sh", "-c", hint)
		cmd.Env = []string{"PATH=" + fakeCLI(t, 0)}
		if out, err := cmd.Output(); err != nil || string(out) != "check\n--repo\n"+dir+"\n" {
			t.Errorf("%q: 得到参数 %q %v", hint, out, err)
		}
		if code, stdout, stderr = call(t.Context(), nil, "--repo", dir); code != exitOK || stdout != "PASS: "+dir+" 符合文档契约\n" || stderr != "" {
			t.Errorf("%s: 初始化后应直接通过检查，退出码 %d，输出 %s%s", name, code, stdout, stderr)
		}

		if pages := pagesOf(t, dir); pages["index.html"] == nil || pages["docs/PROGRESS.html"] == nil {
			t.Errorf("%s: 应能生成伴生站，得到 %d 页", name, len(pages))
		}
	}
}

// fakeCLI 返回一个目录，里面的 keystone 逐行打印收到的参数，再以 code 退出。
func fakeCLI(t *testing.T, code int) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/keystone", fmt.Appendf(nil, "#!/bin/sh\nprintf '%%s\\n' \"$@\"\nexit %d\n", code), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// 已有 Spec 的仓库初始化后同样通过检查，各处链接都能打开那份 Spec。
func TestInitWithExistingSpec(t *testing.T) {
	for _, spec := range []string{"design.md", "v0.1-Demo-spec.md", "v1.0_设计+a@b~(初稿)（二）·x-y.md", "a(b.md"} {
		dir := emptyDir(t, "demo")
		put(t, dir+"/docs/specs/"+spec, "# 我的设计\n")
		if code, stdout, stderr := initialize(t, "--repo", dir); code != exitOK || !strings.Contains(stdout, "已跳过 1 项（原本就有，保持原样）：\n  docs/specs/"+spec+"\n") {
			t.Fatalf("%s: 退出码 %d，输出 %s%s", spec, code, stdout, stderr)
		}
		if code, stdout, stderr := call(t.Context(), nil, "--repo", dir); code != exitOK || stderr != "" {
			t.Errorf("%s: 应通过检查，得到 %s%s", spec, stdout, stderr)
		}
		pages := pagesOf(t, dir)
		target := "docs/specs/" + strings.TrimSuffix(spec, ".md") + ".html"
		if !strings.Contains(string(pages[target]), "我的设计") {
			t.Errorf("没有生成 %s", target)
		}
		for _, page := range []string{"AGENTS.html", "README.html", "docs/PROGRESS.html", "docs/runbook/acceptance.html"} {
			m := regexp.MustCompile(`<a [^>]*href="([^"]+)"[^>]*>[^<]*基线[^<]*</a>`).FindSubmatch(pages[page])
			if m == nil {
				t.Errorf("%s 里没有基线 Spec 的链接", page)
				continue
			}
			href, err := url.PathUnescape(html.UnescapeString(string(m[1])))
			if err != nil || path.Join(path.Dir(page), href) != target {
				t.Errorf("%s 的链接 %s 应打开 %s", page, m[1], target)
			}
		}
	}
}

func pagesOf(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	root, name, err := openRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	site, err := model.Scan(root, name)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := render.Render(site, root, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// 写明了却是空的，或带控制字符的参数一律拒绝，不能悄悄换成默认值。
func TestInitRefusesBadOptions(t *testing.T) {
	dir := emptyDir(t, "demo")
	put(t, dir+"/README.md", "我的")
	for _, args := range [][]string{{"--name="}, {"--name", ""}, {"--version="}, {"--version", ""}, {"--name", "\ndemo"}, {"--name", "demo\t"}, {"--name", " "}, {"--version", "v0.1\n"}} {
		code, stdout, stderr := initialize(t, append(args, "--force", "--repo", dir)...)
		if code != exitUsage || stdout != "" || stderr == "" {
			t.Errorf("%q: 退出码 %d，输出 %s%s", args, code, stdout, stderr)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("参数有误却写入了: %v", entries)
	}
}

func TestInitOutput(t *testing.T) {
	var out strings.Builder
	(&command{stdout: &out}).printResult(scaffold.Result{Created: []string{"a", "b"}, Incomplete: []string{"c"}})
	if want := "已创建 2 项：\n  a\n  b\n可能不完整 1 项（请检查后处理）：\n  c\n"; out.String() != want {
		t.Errorf("得到 %q，应为 %q", out.String(), want)
	}

	dir := emptyDir(t, "demo")
	put(t, dir+"/README.md", "我的")
	if code, stdout, stderr := initialize(t, "--repo", dir); code != exitOK || stderr != "" || !strings.Contains(stdout, "已创建 14 项：\n") || !strings.Contains(stdout, "已跳过 1 项（原本就有，保持原样）：\n  README.md\n") {
		t.Errorf("退出码 %d，输出 %s%s", code, stdout, stderr)
	}
	if code, stdout, _ := initialize(t, "--repo", dir, "--force"); code != exitOK || !strings.Contains(stdout, "已覆盖 11 项：\n  AGENTS.md\n") || !strings.Contains(stdout, "已跳过 4 项") {
		t.Errorf("退出码 %d，输出 %s", code, stdout)
	}

	dir = emptyDir(t, "demo")
	put(t, dir+"/CLAUDE.md", "我的")
	code, stdout, stderr := initialize(t, "--repo", dir, "--force")
	if code != exitFailure || stdout != "" || !strings.Contains(stderr, "没有写入任何文件") || !strings.Contains(stderr, "CLAUDE.md 是普通文件") {
		t.Errorf("退出码 %d，输出 %s%s", code, stdout, stderr)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("有冲突却写入了: %v", entries)
	}
}

// 默认只写当前目录，不像 check 那样向上找仓库。
func TestInitStaysInCurrentDir(t *testing.T) {
	dir := emptyDir(t, "outer")
	mkdir(t, dir+"/.git")
	t.Chdir(mkdir(t, dir+"/inner"))
	if code, _, stderr := initialize(t); code != exitOK {
		t.Fatalf("退出码 %d: %s", code, stderr)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("写到了上级目录: %v", entries)
	}
	if _, err := os.Stat("docs/specs/v0.1-inner-spec.md"); err != nil {
		t.Error(err)
	}
}

// 初始化生成的 acceptance.md 与 Skill 的 hooks-setup.md 钩子片段保持一致且照抄就能用：
// 缺少 keystone 时，会话结束钩子放行，提交钩子拦下。
func TestInitHookSnippets(t *testing.T) {
	dir := emptyDir(t, "demo")
	if code, _, stderr := initialize(t, "--repo", dir); code != exitOK {
		t.Fatal(stderr)
	}
	text, err := os.ReadFile(dir + "/docs/runbook/acceptance.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "hooks-setup.md") {
		t.Fatalf("acceptance.md 不应依赖外部 Skill 路径 hooks-setup.md")
	}
	skillText, err := os.ReadFile("../../skills/keystone/references/hooks-setup.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := func(src []byte, lang string) (found []string) {
		for _, part := range strings.Split(string(src), "```"+lang+"\n")[1:] {
			body, _, _ := strings.Cut(part, "\n```")
			found = append(found, body)
		}
		return found
	}
	type group struct {
		Command string
		Hooks   []struct{ Command string }
	}
	var claude struct{ Hooks map[string][]group }
	var antigravity map[string]map[string][]group
	configs, scripts := blocks(text, "json"), blocks(text, "sh")
	if len(configs) != 2 || len(scripts) != 1 {
		t.Fatalf("acceptance.md 片段数不对: %d %d", len(configs), len(scripts))
	}
	if !slices.Equal(configs, blocks(skillText, "json")) || !slices.Equal(scripts, blocks(skillText, "sh")) {
		t.Fatalf("acceptance.md 与 skills/keystone/references/hooks-setup.md 的钩子片段漂移")
	}
	if err := json.Unmarshal([]byte(configs[0]), &claude); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(configs[1]), &antigravity); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	// 在提交钩子里跑测试时，外层的 GIT_ 变量指向真仓库，不能传给 git init
	outer := t.TempDir()
	t.Setenv("GIT_DIR", outer+"/git")
	t.Setenv("GIT_OBJECT_DIRECTORY", outer+"/objects")
	create := exec.Command(git, "init", "-q", dir)
	create.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if out, err := create.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if entries, _ := os.ReadDir(outer); len(entries) > 0 {
		t.Fatalf("git init 写到了外层: %v", entries)
	}
	if _, err := os.Stat(dir + "/.git/HEAD"); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	link(t, git, bin+"/git")
	sh := func(script string, env ...string) (string, error) {
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Dir = dir
		cmd.Env = append([]string{"PATH=" + bin, "CLAUDE_PROJECT_DIR=" + dir}, env...)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	stops := map[string]string{
		claude.Hooks["Stop"][0].Hooks[0].Command:   "check --repo=" + dir + " --hook claude-stop",
		antigravity["keystone"]["Stop"][0].Command: "check --hook antigravity-stop",
	}
	if len(stops) != 2 {
		t.Fatalf("得到 %q", stops)
	}
	for command := range stops {
		if out, err := sh(command); err != nil || out != "{}" {
			t.Errorf("缺少程序时应放行: %q %v", out, err)
		}
	}
	if out, err := sh(scripts[0]); err == nil {
		t.Errorf("缺少程序时应拦下提交: %q", out)
	}
	link(t, fakeCLI(t, 1)+"/keystone", bin+"/keystone")
	stops[scripts[0]] = "check --repo " + dir
	for command, want := range stops {
		if out, err := sh(command); err == nil || strings.ReplaceAll(out, "\n", " ") != want {
			t.Errorf("应运行 %q 并沿用它的退出码，得到 %q %v", want, out, err)
		}
	}
	if out, err := sh(claude.Hooks["Stop"][0].Hooks[0].Command, "CLAUDE_PROJECT_DIR="); err == nil || strings.ReplaceAll(out, "\n", " ") != "check --hook claude-stop" {
		t.Errorf("未设 CLAUDE_PROJECT_DIR 时应交由 check 自动定位仓库，得到 %q %v", out, err)
	}
	// macOS 默认 zsh 无词分割，--repo="..." 须在 zsh 与含空格路径下保持单 flag 合法
	if zsh, err := exec.LookPath("zsh"); err == nil {
		spaced := dir + "/my project"
		cmd := exec.Command(zsh, "-c", claude.Hooks["Stop"][0].Hooks[0].Command)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + bin, "CLAUDE_PROJECT_DIR=" + spaced}
		out, err := cmd.Output()
		if err == nil || strings.TrimSpace(string(out)) != "check\n--repo="+spaced+"\n--hook\nclaude-stop" {
			t.Errorf("zsh 下含空格路径展开异常: %q %v", out, err)
		}
	}
	if out, err := sh(scripts[0], "SKIP_DOC_GUARDS=1"); err != nil || out != "" {
		t.Errorf("SKIP_DOC_GUARDS=1 应跳过提交检查: %q %v", out, err)
	}
	// pre-commit 通过或 SKIP_DOC_GUARDS=1 时，均不得截断合并在后面的项目原生单测
	okBin := t.TempDir()
	link(t, git, okBin+"/git")
	link(t, fakeCLI(t, 0)+"/keystone", okBin+"/keystone")
	for _, extra := range [][]string{nil, {"SKIP_DOC_GUARDS=1"}} {
		chain := exec.Command("/bin/sh", "-c", scripts[0]+"\necho after-hook")
		chain.Dir = dir
		chain.Env = append([]string{"PATH=" + okBin}, extra...)
		if out, err := chain.Output(); err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "after-hook") {
			t.Errorf("pre-commit (%v) 应继续执行后续命令，得到 %q %v", extra, out, err)
		}
	}
}
