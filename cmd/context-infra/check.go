package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"context-infra/internal/guard"
)

// decisions 是各种 Stop Hook 里表示“还不能停”的写法。
var decisions = map[string]string{"antigravity-stop": "continue", "claude-stop": "block"}

func (c *command) check(args []string) int {
	repo := c.String("repo", "", "目标仓库目录")
	config := c.String("config", "", "守卫配置文件")
	hook := ""
	c.Func("hook", "以 Agent Stop Hook 协议输出", func(kind string) error {
		if hook = kind; decisions[kind] == "" {
			return errors.New("只支持 antigravity-stop 或 claude-stop")
		}
		return nil
	})
	if code, ok := c.parse(args); !ok {
		return code
	}
	if hook != "" {
		return c.hook(hook, *repo, *config)
	}
	if *repo == "" {
		*repo = findRepo(".")
	}
	dir, report, err := c.inspect(*repo, *config)
	if errors.Is(err, guard.ErrConfig) {
		return c.fail(exitUsage, "%v", err)
	} else if err != nil {
		return c.fail(exitFailure, "%v", err)
	}
	for _, f := range report.Warnings {
		fmt.Fprintln(c.stderr, "WARN: "+describe(f))
	}
	if n := len(report.Errors); n > 0 {
		fmt.Fprintf(c.stderr, "FAIL: %s 有 %d 处违规：\n%s", dir, n, list(report.Errors))
		return exitFailure
	}
	fmt.Fprintf(c.stdout, "PASS: %s 符合文档契约\n", dir)
	return exitOK
}

// findRepo 从 start 起逐级向上找含有 .git 的目录，找不到时就用 start。
func findRepo(start string) string {
	dir, _, _, err := resolve(start)
	for err == nil {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	return start
}

// inspect 检查仓库 repo，并返回它的真实路径。
func (c *command) inspect(repo, config string) (string, guard.Report, error) {
	root, _, err := openRepo(repo)
	if err != nil {
		return "", guard.Report{}, fmt.Errorf("无法打开仓库目录: %w", err)
	}
	defer root.Close()
	cfg, err := guard.Load(root, config)
	if err != nil {
		return "", guard.Report{}, err
	}
	report, err := guard.Check(c.ctx, root, cfg)
	if err != nil {
		err = fmt.Errorf("检查没能完成: %w", err)
	}
	return root.Name(), report, err
}

func describe(f guard.Finding) string {
	at := f.Path
	if f.Line > 0 {
		at += fmt.Sprint(":", f.Line)
	}
	return fmt.Sprintf("[%s] %s %s", f.Rule, at, f.Message)
}

// list 把违规逐条编号，每条一行。
func list(found []guard.Finding) string {
	var b strings.Builder
	for i, f := range found {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, describe(f))
	}
	return b.String()
}

// hook 按 Stop Hook 协议检查：标准输出只有一行 JSON，{} 表示放行。检查自己出错时也放行，免得一直拦着 Agent。
func (c *command) hook(kind, repo, config string) int {
	reason, err := c.objection(kind, repo, config)
	if err != nil {
		fmt.Fprintf(c.stderr, "WARN: 文档守卫没能完成检查，这次放行: %v\n", err)
	}
	reply := map[string]string{}
	if reason != "" {
		reply = map[string]string{"decision": decisions[kind], "reason": reason}
	}
	out := json.NewEncoder(c.stdout)
	out.SetEscapeHTML(false)
	out.Encode(reply)
	return exitOK
}

// objection 返回不让 Agent 停下的理由，为空即放行。
func (c *command) objection(kind, repo, config string) (reason string, err error) {
	defer func() { // 崩溃的退出码是 2，Claude Code 会当成拦截
		if r := recover(); r != nil {
			reason, err = "", fmt.Errorf("内部错误: %v", r)
		}
	}()
	event, err := c.event()
	if err != nil {
		return "", err
	}
	if os.Getenv("SKIP_DOC_GUARDS") == "1" || resumed(kind, event) {
		return "", nil
	}
	if repo == "" {
		repo = findRepo(workspace(event))
	}
	_, report, err := c.inspect(repo, config)
	if errors.Is(err, guard.ErrConfig) {
		return fmt.Sprintf("文档守卫无法检查：%v。请修正后运行 context-infra check 确认。", err), nil
	}
	n := len(report.Errors)
	if err != nil || n == 0 {
		return "", err
	}
	const most = 10
	reason = fmt.Sprintf("文档守卫发现 %d 处违规。写代码、文档、调研或改配置都要遵守目录布局与 docs/TREE.md 登记，请先逐条修正，运行 context-infra check 通过后再结束：\n%s", n, list(report.Errors[:min(n, most)]))
	if n > most {
		reason += fmt.Sprintf("  ……还有 %d 处，运行 context-infra check 查看\n", n-most)
	}
	return reason, nil
}

// event 读取标准输入里的 Hook 事件；是终端、为空或不是 JSON 对象时为空，读到一半出错则返回错误。对方一直不关标准输入时，取消即返回。
func (c *command) event() (event map[string]any, err error) {
	if f, ok := c.stdin.(*os.File); ok {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice != 0 {
			return nil, nil
		}
	}
	var data []byte
	done := make(chan error, 1)
	go func() {
		var err error
		data, err = io.ReadAll(c.stdin)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return nil, fmt.Errorf("读取标准输入失败: %w", err)
		}
		json.Unmarshal(data, &event) // 不是对象时 event 仍为空
		return event, nil
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	}
}

// resumed 判断 Agent 是否已被拦过一次而继续工作，或者不是自己要停下的；这时再拦会没完没了。
func resumed(kind string, event map[string]any) bool {
	truthy := func(key string) bool {
		v := event[key]
		return v != nil && v != false && v != "" && v != 0.0
	}
	if kind == "claude-stop" {
		return truthy("stop_hook_active")
	}
	return truthy("continuationActive") || truthy("terminationReason") && event["terminationReason"] != "NO_TOOL_CALL"
}

// workspace 返回事件里 Agent 所在的目录，没有时为当前目录。
func workspace(event map[string]any) string {
	if dir, _ := event["cwd"].(string); dir != "" {
		return dir
	}
	if all, _ := event["workspacePaths"].([]any); len(all) > 0 {
		if dir, _ := all[0].(string); dir != "" {
			return dir
		}
	}
	return "."
}
