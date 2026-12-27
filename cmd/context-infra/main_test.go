package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"html"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"context-infra/internal/server"
)

func TestExitCodes(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	repo := t.TempDir()
	file := filepath.Join(repo, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args string
		code int
		say  string
	}{
		{"", 2, "用法"}, {"help", 0, "用法"}, {"dev -h", 0, "用法"}, {"serve", 2, `未知命令 "serve"`},
		{"dev --nope", 2, "nope"}, {"dev extra", 2, `多余的参数 "extra"`}, {"dev --addr 0.0.0.0:4173", 2, "回环"}, {"dev --addr 4173", 2, "监听地址无效"},
		{"dev --addr 127.0.0.1:65536", 2, "监听地址无效"}, {"dev --addr 127.0.0.1:", 2, "监听地址无效"}, {"dev --addr [[::1]]:0", 2, "监听地址无效"},
		{"dev --repo " + repo + "/missing", 1, "无法打开仓库目录"}, {"dev --repo " + file, 1, "无法打开仓库目录"},
		{"dev --repo " + repo + " --addr " + busy.Addr().String(), 1, "无法监听"},
		{"build", 2, "--out"}, {"build --out x y", 2, "多余的参数"}, {"build --repo " + repo + "/missing --out x", 1, "无法打开仓库目录"},
		{"build --repo " + repo + " --out " + repo + "/site", 1, "它在源仓库里"}, {"build --repo " + repo + " --out=", 2, "--out"},
		{"check --repo " + repo, 1, "FAIL"}, {"check --repo " + repo + "/missing", 1, "无法打开仓库目录"}, {"check --repo " + repo + " --config " + file, 2, "配置文件"},
		{"check --repo " + repo + " --hook claude-stop", 0, `"block"`}, {"check --hook other", 2, "只支持"}, {"check --hook=", 2, "只支持"}, {"check x", 2, "多余的参数"},
		{"init --bad", 2, "bad"}, {"init x", 2, "多余的参数"}, {"init --repo=", 2, "--repo 不能为空"}, {"init --repo " + repo + "/missing", 1, "无法打开仓库目录"},
		{"init --repo " + repo + " --version 1.0", 2, `版本 "1.0"`}, {"init --repo " + repo + " --name a*b", 2, `项目名 "a*b"`},
	} {
		var stdout, stderr strings.Builder
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // 误启动服务时也能结束
		code := run(ctx, strings.Fields(c.args), strings.NewReader(""), &stdout, &stderr)
		cancel()
		if code != c.code || !strings.Contains(stdout.String()+stderr.String(), c.say) {
			t.Errorf("%q: 退出码 %d，应为 %d；输出 %s%s", c.args, code, c.code, &stdout, &stderr)
		}
	}
	if entries, _ := os.ReadDir(repo); len(entries) != 1 {
		t.Errorf("这些命令都不得写文件: %v", entries)
	}
}

// devRun 是在测试内运行的一次 dev。
type devRun struct {
	base   string
	limit  time.Duration
	cancel context.CancelFunc
	done   chan int
	stderr strings.Builder // 仅在 done 之后读取
}

// startDev 启动 dev 并等到地址打印出来；启动失败时立即返回退出码与错误输出。
func startDev(t *testing.T, args ...string) (*devRun, error) {
	t.Helper()
	d, err := launch(5*time.Second, func(ctx context.Context, stdout, stderr io.Writer) int {
		return run(ctx, append([]string{"dev"}, args...), nil, stdout, stderr)
	})
	if err == nil {
		t.Cleanup(d.cancel)
	}
	return d, err
}

// launch 在后台运行 dev 并等待首行输出。等待启动与等待退出各以 limit 为限，dev 既不输出也不退出时同样会返回。
func launch(limit time.Duration, dev func(ctx context.Context, stdout, stderr io.Writer) int) (*devRun, error) {
	ctx, cancel := context.WithCancel(context.Background())
	d := &devRun{limit: limit, cancel: cancel, done: make(chan int, 1)}
	out, in := io.Pipe()
	go func() {
		code := dev(ctx, in, &d.stderr)
		in.Close() // 让等待首行的一方立刻得知已退出
		d.done <- code
	}()
	timer := time.AfterFunc(limit, func() { in.CloseWithError(fmt.Errorf("%v 内没有输出", limit)) })
	defer timer.Stop()
	banner, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("启动失败: %w", errors.Join(err, d.wait()))
	}
	d.base = regexp.MustCompile(`http://127\.0\.0\.1:\d+/`).FindString(banner)
	return d, nil
}

// wait 取消运行并等待退出，不是干净退出时返回错误。
func (d *devRun) wait() error {
	d.cancel()
	select {
	case code := <-d.done:
		if code != 0 || d.stderr.Len() > 0 {
			return fmt.Errorf("退出码 %d: %s", code, &d.stderr)
		}
		return nil
	case <-time.After(d.limit): // 此时 stderr 仍可能被写入，不能读取
		return fmt.Errorf("取消后 %v 内没有退出", d.limit)
	}
}

func (d *devRun) stop(t *testing.T) {
	t.Helper()
	if err := d.wait(); err != nil {
		t.Fatal(err)
	}
}

func (d *devRun) get(t *testing.T, path string) (string, http.Header) {
	t.Helper()
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get(d.base + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("%s: %d %v %s", path, res.StatusCode, err, body)
	}
	return string(body), res.Header
}

type event struct{ Version, Error string }

// events 订阅热更新；返回的函数取下一条事件，ctx 到期时返回错误而不会一直等待。
func (d *devRun) events(ctx context.Context) (func() (event, error), error) {
	req, err := http.NewRequestWithContext(ctx, "GET", d.base+strings.TrimPrefix(server.EventsPath, "/"), nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { res.Body.Close() })
	lines := bufio.NewScanner(res.Body)
	return func() (event, error) {
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var e event
				err := json.Unmarshal([]byte(data), &e)
				return e, err
			}
		}
		return event{}, fmt.Errorf("没有等到事件: %v", errors.Join(lines.Err(), ctx.Err()))
	}, nil
}

func digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// fingerprint 记录目录内的全部路径与内容哈希。
func fingerprint(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			out[name] = "目录"
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			out[name], err = os.Readlink(p)
			return err
		}
		data, err := os.ReadFile(p)
		out[name] = digest(string(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// 端到端：取页、改文档、收到通知、看到新内容、优雅退出；全程除测试自己的改动外，仓库内容不变。
func TestDevEndToEnd(t *testing.T) {
	repo := newRepo(t, map[string]string{"README.md": "# R", "docs/a.md": "# 旧标题", "docs/ui/p.html": "<p>"})
	want := fingerprint(t, repo) // 启动之前
	d, err := startDev(t, "--repo", repo, "--addr", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d.get(t, "")
	page, header := d.get(t, "docs/a.html")
	if got := fingerprint(t, repo); !maps.Equal(got, want) {
		t.Fatalf("启动与取页改动了仓库\n got %v\nwant %v", got, want)
	}
	meta := html.UnescapeString(regexp.MustCompile(`Content-Security-Policy" content="([^"]*)"`).FindStringSubmatch(page)[1])
	split := func(csp string) []string { s := strings.Split(csp, "; "); slices.Sort(s); return s }
	if !slices.Equal(split(meta), split(server.CSP)) || header.Get("Content-Security-Policy") != server.CSP {
		t.Errorf("页面与响应头的 CSP 取交集生效，两者必须一致\nmeta   %s\nheader %s", meta, server.CSP)
	}
	for name, want := range map[string]string{"_ci/style.css": "text/css", "_ci/app.js": "text/javascript"} {
		if body, header := d.get(t, name); !strings.HasPrefix(header.Get("Content-Type"), want) || body == "" {
			t.Errorf("%s 类型为 %q，%d 字节", name, header.Get("Content-Type"), len(body))
		}
	}
	if script, _ := d.get(t, "_ci/app.js"); !strings.Contains(script, "EventSource('"+server.EventsPath+"')") {
		t.Errorf("脚本应连接 %s", server.EventsPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	next, err := d.events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, err := next()
	if err != nil || first.Version == "" || first.Error != "" {
		t.Fatalf("首个事件 = %+v %v", first, err)
	}
	if !strings.HasPrefix(page, "<!DOCTYPE html>\n<html lang=\"zh-CN\" data-dev data-version=\""+first.Version+"\">\n") {
		t.Errorf("dev 页面应启用热更新，并带上与推送一致的版本 %s: %.120s", first.Version, page)
	}
	if err := os.WriteFile(filepath.Join(repo, "docs/a.md"), []byte("# 新标题"), 0o644); err != nil { // 与旧内容等长
		t.Fatal(err)
	}
	want["docs/a.md"] = digest("# 新标题")
	second, err := next()
	if err != nil || second.Version == "" || second.Version == first.Version || second.Error != "" {
		t.Fatalf("更新事件 = %+v %v", second, err)
	}
	if page, _ = d.get(t, "docs/a.html"); !strings.Contains(page, "新标题") {
		t.Error("重建后仍是旧内容")
	}
	d.stop(t)
	if got := fingerprint(t, repo); !maps.Equal(got, want) {
		t.Errorf("仓库被改动\n got %v\nwant %v", got, want)
	}
}

func TestDevKeepsOldPagesWhileRepoIsUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 不受文件权限限制")
	}
	repo := newRepo(t, map[string]string{"docs/a.md": "# 旧标题"})
	d, err := startDev(t, "--repo", repo, "--addr", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	next, err := d.events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, err := next()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(repo, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(repo, 0o755)
	if e, err := next(); err != nil || e.Error == "" || e.Version != first.Version {
		t.Errorf("失去权限时应报错并保留旧版: %+v %v", e, err)
	}
	if page, _ := d.get(t, "docs/a.html"); !strings.Contains(page, "旧标题") {
		t.Error("失去权限期间应继续提供旧页")
	}
	if err := os.Chmod(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if e, err := next(); err != nil || e != first {
		t.Errorf("恢复权限后应清除错误: %+v %v", e, err)
	}
	d.stop(t)
}

// 以下核对测试工具自身：能发现改动，也不会无限等待。
func TestFingerprintCatchesEveryKindOfChange(t *testing.T) {
	files := map[string]string{"docs/a.md": "原文"}
	base := fingerprint(t, newRepo(t, files))
	if !maps.Equal(base, fingerprint(t, newRepo(t, files))) {
		t.Error("相同内容应得到相同指纹")
	}
	for what, changed := range map[string]map[string]string{
		"等长改写": {"docs/a.md": "改写"}, "多出文件": {"docs/a.md": "原文", "docs/.cache": ""}, "改名": {"docs/b.md": "原文"}, "缺失": {"docs/x/a.md": "原文"},
	} {
		if maps.Equal(base, fingerprint(t, newRepo(t, changed))) {
			t.Errorf("%s 没有被发现", what)
		}
	}
}

func TestHelpersNeverHang(t *testing.T) {
	begin := time.Now()
	if _, err := startDev(t, "--repo", filepath.Join(t.TempDir(), "没有"), "--addr", "127.0.0.1:0"); err == nil || !strings.Contains(err.Error(), "退出码 1") {
		t.Errorf("启动失败应立即返回: %v", err)
	}
	d, err := startDev(t, "--repo", t.TempDir(), "--addr", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	next, err := d.events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next(); err != nil {
		t.Fatal(err)
	}
	if e, err := next(); err == nil {
		t.Errorf("没有改动却收到事件: %+v", e)
	}
	d.stop(t)
	if used := time.Since(begin); used > 4*time.Second {
		t.Errorf("用了 %v", used)
	}
}

func TestLaunchTimesOutOnUnresponsiveProcess(t *testing.T) {
	const limit = 100 * time.Millisecond
	release := make(chan struct{})
	defer close(release)
	for what, c := range map[string]struct {
		dev  func(ctx context.Context, stdout, stderr io.Writer) int
		want []string
	}{
		"不输出也不退出": {func(context.Context, io.Writer, io.Writer) int { <-release; return 0 }, []string{"内没有输出", "内没有退出"}},
		"不输出但响应取消": {func(ctx context.Context, _, stderr io.Writer) int {
			<-ctx.Done()
			fmt.Fprint(stderr, "已取消")
			return 3
		}, []string{"内没有输出", "退出码 3: 已取消"}},
		"有输出但不退出": {func(_ context.Context, stdout, _ io.Writer) int {
			fmt.Fprintln(stdout, "http://127.0.0.1:1/")
			<-release
			return 0
		}, []string{"内没有退出"}},
	} {
		result := make(chan error, 1)
		go func() {
			d, err := launch(limit, c.dev)
			if err == nil {
				err = d.wait()
			}
			result <- err
		}()
		select {
		case err := <-result:
			for _, w := range c.want {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Errorf("%s：错误 %v 应含 %q", what, err, w)
				}
			}
		case <-time.After(20 * limit):
			t.Errorf("%s：launch 没有按时返回", what)
		}
	}
}

// 图片所在目录失去权限：首次启动直接报错；运行中保留旧页并报错，恢复后自行清除。
func TestDevReportsUnreachableImages(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 不受文件权限限制")
	}
	t.Parallel()
	repo := newRepo(t, map[string]string{"docs/a.md": "# 旧标题\n![图](../assets/a.png)", "assets/a.png": "\x89PNG\r\n\x1a\n"})
	assets, args := filepath.Join(repo, "assets"), []string{"--repo", repo, "--addr", "127.0.0.1:0"}
	chmod := func(mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(assets, mode); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Chmod(assets, 0o755)

	chmod(0)
	if _, err := startDev(t, args...); err == nil || !strings.Contains(err.Error(), "退出码 1") || !strings.Contains(err.Error(), "assets/a.png") {
		t.Fatalf("首次启动应报告读不到的图片: %v", err)
	}
	chmod(0o755)
	d, err := startDev(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	next, err := d.events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, err := next()
	if err != nil {
		t.Fatal(err)
	}
	chmod(0)
	if err := os.WriteFile(filepath.Join(repo, "docs/a.md"), []byte("# 新标题\n![图](../assets/a.png)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e, err := next(); err != nil || e.Version != first.Version || !strings.Contains(e.Error, "assets/a.png") {
		t.Errorf("应保留旧版并报错: %+v %v", e, err)
	}
	if page, _ := d.get(t, "docs/a.html"); !strings.Contains(page, "旧标题") {
		t.Error("出错期间应继续提供旧页")
	}
	chmod(0o755)
	if e, err := next(); err != nil || e.Version == first.Version || e.Error != "" {
		t.Errorf("恢复后应更新并清除错误: %+v %v", e, err)
	}
	if page, _ := d.get(t, "docs/a.html"); !strings.Contains(page, "新标题") || !strings.Contains(page, `<img src="../assets/a.png"`) {
		t.Error("恢复后应提供新页与图片")
	}
	d.stop(t)
}

// packages 登记全部的包，及其可以依赖的内部包。
var packages = map[string][]string{
	"cmd/context-infra": {"model", "render", "server", "guard", "scaffold"},
	"internal/model":    {}, "internal/server": {}, "internal/render": {"model", "assets"}, "internal/assets": {}, "internal/guard": {}, "internal/scaffold": {},
}

// 包依赖只能沿既定方向；第三方只有 Goldmark，model 只用它解析，不得产出 HTML。
func TestPackageBoundaries(t *testing.T) {
	const module = "context-infra/internal/"
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".go" || strings.HasSuffix(p, "_test.go") {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(strings.TrimPrefix(p, "../../")))
		rules, known := packages[pkg]
		if !known {
			t.Errorf("%s: 新包须先在此登记允许的依赖", pkg)
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, src, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)
			internal, ok := strings.CutPrefix(name, module)
			switch {
			case ok && !slices.Contains(rules, internal):
				t.Errorf("%s 不得依赖 %s", pkg, name)
			case !ok && strings.Contains(strings.Split(name, "/")[0], ".") &&
				!((pkg == "internal/render" || pkg == "internal/model") && strings.HasPrefix(name, "github.com/yuin/goldmark")):
				t.Errorf("%s 不得引入第三方依赖 %s", pkg, name)
			case (pkg == "internal/model" || pkg == "internal/guard" || pkg == "internal/scaffold") && strings.HasPrefix(name, "net"):
				t.Errorf("%s 只处理本地文件，不得依赖 %s", pkg, name)
			case pkg == "internal/model" && (name == "html/template" || strings.Contains(name, "goldmark/renderer")):
				t.Errorf("model 只做扫描与解析，不得依赖 %s", name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// writeRe 是会写盘的标准库函数与方法的全名；syscall 与子进程可以绕过它们，任何调用都算。
var writeRe = regexp.MustCompile(`^(?:os\.(?:Create|CreateTemp|WriteFile|OpenFile|Mkdir|MkdirAll|MkdirTemp|Remove|RemoveAll|Rename|Chmod|Chown|Lchown|Chtimes|Link|Symlink|Truncate|CopyFS|NewFile|StartProcess)|` +
	`\(\*os\.(?:Root|File)\)\.(?:Create|WriteFile|OpenFile|Mkdir|MkdirAll|Remove|RemoveAll|Rename|Chmod|Chown|Lchown|Chtimes|Link|Symlink|Truncate|Write|WriteAt|WriteString|ReadFrom)|` +
	`io/ioutil\.(?:WriteFile|TempFile|TempDir)|syscall\..+|os/exec\..+|\(\*os/exec\.\w+\)\..+)$`)

// writesIn 按类型检查的结果列出引用到的写盘与子进程函数，形如“文件 函数全名”。认的是真实的包与接收者类型，改名导入、换变量名都一样。
func writesIn(fset *token.FileSet, pkg string, files []*ast.File, from types.Importer) (found []string, err error) {
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: from}).Check(pkg, fset, files, info); err != nil {
		return nil, err
	}
	for id, obj := range info.Uses {
		if f, ok := obj.(*types.Func); ok && writeRe.MatchString(f.FullName()) {
			found = append(found, fset.PositionFor(id.Pos(), false).Filename+" "+f.FullName())
		}
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// exportFiles 解析“包路径=导出数据文件”的逐行清单；文件路径里可以有空格和等号。
func exportFiles(list string) map[string]string {
	files := map[string]string{}
	for line := range strings.Lines(list) {
		name, file, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "=")
		files[name] = file
	}
	return files
}

func TestExportFilesKeepSpaces(t *testing.T) {
	got := exportFiles("os=/Users/me/Go Build Cache/ab/x=1-d\nunsafe=\r\nio/fs=/c/y-d\n")
	if want := map[string]string{"os": "/Users/me/Go Build Cache/ab/x=1-d", "unsafe": "", "io/fs": "/c/y-d"}; !maps.Equal(got, want) {
		t.Errorf("得到 %q，应为 %q", got, want)
	}
}

// exports 返回读取本仓全部依赖导出数据的导入器。
func exports(t *testing.T, fset *token.FileSet) types.Importer {
	t.Helper()
	cmd := exec.Command("go", "list", "-export", "-deps", "-f", "{{.ImportPath}}={{.Export}}", "./...", "io/ioutil") // go test 已把同版本的 go 放在 PATH 最前
	cmd.Dir = "../.."
	list, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	files := exportFiles(string(list))
	return importer.ForCompiler(fset, "gc", func(name string) (io.ReadCloser, error) { return os.Open(files[name]) })
}

// 全仓只有三个文件能写盘，另有两个文件能启动子进程；除了 init，对目标仓库严格只读。
// build.go 只能经由目录句柄新建；对换与删除只能走 build_rename.go，那里只认单段名字；scaffold/write.go 只新建或就地改写，不能删除；main.go 只用来打开浏览器，guard/git.go 只用来查询 git。
func TestOnlyBuildWritesToDisk(t *testing.T) {
	allowed := []string{
		"cmd/context-infra/build.go (*os.Root).Mkdir", "cmd/context-infra/build.go (*os.Root).OpenFile", "cmd/context-infra/build.go (*os.File).Write",
		"cmd/context-infra/build_rename.go syscall.Syscall6", "cmd/context-infra/build_rename.go syscall.BytePtrFromString",
		"cmd/context-infra/main.go os/exec.Command", "cmd/context-infra/main.go (*os/exec.Cmd).Run",
		"internal/guard/git.go os/exec.CommandContext", "internal/guard/git.go (*os/exec.Cmd).Output",
		"internal/scaffold/write.go (*os.Root).Mkdir", "internal/scaffold/write.go (*os.Root).OpenFile", "internal/scaffold/write.go (*os.File).WriteAt",
		"internal/scaffold/write.go (*os.File).Truncate", "internal/scaffold/write.go os.Symlink",
	}
	fset := token.NewFileSet()
	from := exports(t, fset)
	var seen []string
	for dir := range packages {
		names, err := filepath.Glob("../../" + dir + "/*.go")
		if err != nil || names == nil {
			t.Fatalf("%s: %v", dir, err)
		}
		var files []*ast.File
		for _, name := range names {
			file := dir + "/" + filepath.Base(name)
			if match, err := build.Default.MatchFile(filepath.Dir(name), filepath.Base(name)); err != nil {
				t.Fatal(err)
			} else if strings.HasSuffix(name, "_test.go") {
				continue
			} else if !match { // 其他平台的文件不参与本机类型检查，只许是原子对换与删除的两份实现
				if !strings.HasPrefix(file, "cmd/context-infra/build_rename") {
					t.Errorf("%s 只在其他平台编译，写盘守卫查不到它", file)
				}
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parser.ParseFile(fset, file, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, parsed)
		}
		found, err := writesIn(fset, dir, files, from)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, found...)
	}
	for _, f := range seen {
		if !slices.Contains(allowed, f) {
			t.Errorf("%s: 不得写盘或启动子进程；生成骨架请走 scaffold/write.go，删除请用 removeDir、removeFile，查询 git 请用 guard 的 git", f)
		}
	}
	for _, f := range allowed {
		if !slices.Contains(seen, f) {
			t.Errorf("%s: 例外名单里有，实际没用到，请从名单里删掉", f)
		}
	}
}

// 守卫自身：换个写法照样认得出，只读的与碰巧同名的不误报。
func TestWriteGuardSeesThroughNames(t *testing.T) {
	fset := token.NewFileSet()
	from := exports(t, fset)
	for body, want := range map[string]string{
		`import disk "os"; func f() { disk.WriteFile("x", nil, 0) }`:                                                                "os.WriteFile",
		`import . "os"; func f() { RemoveAll("x") }`:                                                                                "os.RemoveAll",
		`import "os"; var gone = os.Remove`:                                                                                         "os.Remove",
		`import "os"; func f(anything *os.Root) { anything.Mkdir("x", 0) }`:                                                         "(*os.Root).Mkdir",
		`import "os"; type box struct{ *os.Root }; func f(b box) { b.Remove("x") }`:                                                 "(*os.Root).Remove",
		`import "os"; var gone = (*os.Root).Create`:                                                                                 "(*os.Root).Create",
		`import "os"; func f() { h, _ := os.Open("x"); h.WriteString("y") }`:                                                        "(*os.File).WriteString",
		`import old "io/ioutil"; func f() { old.WriteFile("x", nil, 0) }`:                                                           "io/ioutil.WriteFile",
		`import sys "syscall"; func f() { sys.Unlink("x") }`:                                                                        "syscall.Unlink",
		`import "os"; func f(root *os.Root) { root.Open("x"); root.Stat("x"); root.OpenRoot("x"); os.ReadFile("x"); os.Stat("x") }`: "",
		`import "strings"; func f(w *strings.Builder) { w.WriteString("x") }`:                                                       "",
		`type disk struct{}; func (disk) WriteFile() {}; func f() { var os disk; os.WriteFile() }`:                                  "",
		`import "os"; var start = os.StartProcess`:                                                                                  "os.StartProcess",
		`import sh "os/exec"; func f() { sh.Command("x") }`:                                                                         "os/exec.Command",
		`import "os/exec"; func f(any *exec.Cmd) { any.Start() }`:                                                                   "(*os/exec.Cmd).Start",
		`import "os/exec"; type box struct{ *exec.Cmd }; func f(b box) { b.Output() }`:                                              "(*os/exec.Cmd).Output",
		`import "os/exec"; func f(c *exec.Cmd, err *exec.ExitError) { c.Env = nil; _ = err.Stderr }`:                                "",
		"import \"os\"\n//line build.go:1\nvar gone = os.Remove":                                                                    "os.Remove", // 冒充白名单里的文件名
		`import "syscall"; var stop = syscall.SIGTERM`:                                                                              "",
	} {
		file, err := parser.ParseFile(fset, "x.go", "package x; "+body, 0)
		if err != nil {
			t.Fatal(err)
		}
		found, err := writesIn(fset, "x", []*ast.File{file}, from)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimPrefix(strings.Join(found, ","), "x.go "); got != want {
			t.Errorf("%s\n认出 %q，应为 %q", body, got, want)
		}
	}
}
