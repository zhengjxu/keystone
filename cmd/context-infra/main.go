// Command context-infra 把遵循纯 Markdown 工程记忆规范的仓库渲染成本地伴生文档站。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"

	"context-infra/internal/model"
	"context-infra/internal/render"
	"context-infra/internal/server"
)

// 退出码：0 正常，1 运行错误，2 参数非法。
const (
	exitOK = iota
	exitFailure
	exitUsage
)

const usage = `用法：context-infra <命令> [参数]

命令：
  dev     启动本机热更新伴生站   [--repo <目录>] [--addr <host:port>] [--open]
  build   导出离线静态站         [--repo <目录>] --out <目录>
  check   检查文档结构与断链     [--repo <目录>] [--config <文件>] [--hook antigravity-stop|claude-stop]
  init    生成工程记忆骨架       [--repo <目录>] [--name <名称>] [--version <版本>] [--force]
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	c := &command{FlagSet: flag.NewFlagSet(args[0], flag.ContinueOnError), ctx: ctx, stdout: stdout, stderr: stderr}
	c.SetOutput(stderr)
	c.Usage = func() { fmt.Fprint(stderr, usage) }
	switch args[0] {
	case "dev":
		return c.dev(args[1:])
	case "build":
		return c.build(args[1:])
	case "check":
		return c.check(args[1:])
	case "init":
		return c.init(args[1:])
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	}
	return c.fail(exitUsage, "未知命令 %q\n\n%s", args[0], usage)
}

type command struct {
	*flag.FlagSet
	ctx            context.Context
	stdout, stderr io.Writer
}

func (c *command) fail(code int, format string, args ...any) int {
	fmt.Fprintf(c.stderr, "context-infra: "+format+"\n", args...)
	return code
}

// parse 返回 ok 为 false 时应立即以 code 退出。
func (c *command) parse(args []string) (code int, ok bool) {
	switch err := c.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return exitOK, false
	case err != nil:
		return exitUsage, false
	case c.NArg() > 0:
		return c.fail(exitUsage, "多余的参数 %q", c.Arg(0)), false
	}
	return exitOK, true
}

func (c *command) dev(args []string) int {
	repo := c.String("repo", ".", "目标仓库目录")
	addr := c.String("addr", "127.0.0.1:4173", "监听地址，仅限本机回环")
	open := c.Bool("open", false, "启动后打开浏览器")
	if code, ok := c.parse(args); !ok {
		return code
	}
	root, name, err := openRepo(*repo)
	if err != nil {
		return c.fail(exitFailure, "无法打开仓库目录: %v", err)
	}
	defer root.Close()
	ln, err := server.Listen(*addr) // 先占端口，被占用时立即报错
	if errors.Is(err, server.ErrAddr) {
		return c.fail(exitUsage, "%v", err)
	}
	if err != nil {
		return c.fail(exitFailure, "无法监听 %s: %v", *addr, err)
	}
	srv, err := server.New(source(root, name))
	if err != nil {
		ln.Close()
		return c.fail(exitFailure, "%v", err)
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Fprintf(c.stdout, "%s 的伴生站已启动：%s（Ctrl+C 退出）\n", name, url)
	if *open {
		if err := openBrowser(url); err != nil {
			c.fail(exitOK, "无法打开浏览器，请手动访问 %s: %v", url, err)
		}
	}
	if err := srv.Run(c.ctx, ln); err != nil {
		return c.fail(exitFailure, "服务异常退出: %v", err)
	}
	return exitOK
}

// openRepo 打开只读边界，并返回目录名作为项目名的后备。
func openRepo(dir string) (*os.Root, string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(abs)
	return root, filepath.Base(abs), err
}

func source(root *os.Root, name string) server.Source {
	return server.Source{
		Snapshot: func() (string, error) { return model.Snapshot(root) },
		Build: func() (map[string][]byte, error) {
			site, err := model.Scan(root, name)
			if err != nil {
				return nil, err
			}
			return render.Render(site, root, render.Options{Dev: true})
		},
	}
}

func openBrowser(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	return exec.Command(name, args...).Run()
}

func (c *command) build(args []string) int {
	c.String("repo", ".", "目标仓库目录")
	out := c.String("out", "", "输出目录（必填）")
	if code, ok := c.parse(args); !ok {
		return code
	}
	if *out == "" {
		return c.fail(exitUsage, "build 必须指定 --out <目录>")
	}
	return c.notYet("M2")
}

func (c *command) check(args []string) int {
	c.String("repo", ".", "目标仓库目录")
	c.String("config", "", "守卫配置文件")
	hook := c.String("hook", "", "以 Agent Stop Hook 协议输出")
	if code, ok := c.parse(args); !ok {
		return code
	}
	if !slices.Contains([]string{"", "antigravity-stop", "claude-stop"}, *hook) {
		return c.fail(exitUsage, "--hook 只支持 antigravity-stop 或 claude-stop")
	}
	return c.notYet("M3")
}

func (c *command) init(args []string) int {
	c.String("repo", ".", "目标仓库目录")
	c.String("name", "", "项目名称")
	c.String("version", "v0.1", "初始版本")
	c.Bool("force", false, "覆盖已有文件")
	if code, ok := c.parse(args); !ok {
		return code
	}
	return c.notYet("M3")
}

func (c *command) notYet(milestone string) int {
	return c.fail(exitFailure, "%s 尚未实现，将在 %s 提供", c.Name(), milestone)
}
