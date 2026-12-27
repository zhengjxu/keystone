package main

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"

	"context-infra/internal/scaffold"
)

func (c *command) init(args []string) int {
	repo := c.String("repo", ".", "目标仓库目录")
	name := c.String("name", "", "项目名称，默认用目录名")
	version := c.String("version", "", "初始版本，默认 v0.1")
	force := c.Bool("force", false, "覆盖已有的骨架文档")
	if code, ok := c.parse(args); !ok {
		return code
	}
	blank := ""
	c.Visit(func(f *flag.Flag) { // 写明了却是空的，多半是脚本里的变量没有取到值，不能当作没写
		if f.Value.String() == "" {
			blank = f.Name
		}
	})
	if blank != "" {
		return c.fail(exitUsage, "--%s 不能为空", blank)
	}
	root, _, err := openRepo(*repo)
	if err != nil {
		return c.fail(exitFailure, "无法打开仓库目录: %v", err)
	}
	defer root.Close()
	made, err := scaffold.Init(root, scaffold.Options{Name: *name, Version: *version, Force: *force})
	c.printResult(made)
	if errors.Is(err, scaffold.ErrOption) {
		return c.fail(exitUsage, "%v", err)
	}
	if err != nil {
		return c.fail(exitFailure, "初始化 %s 没有完成: %v", root.Name(), err)
	}
	fmt.Fprintf(c.stdout, "接下来补全各文档里的“待填”处，再运行：\n  context-infra check --repo %s\n", quote(root.Name()))
	return exitOK
}

func (c *command) printResult(r scaffold.Result) {
	for _, group := range []struct {
		say   string
		files []string
	}{
		{"已创建 %d 项：", r.Created}, {"已覆盖 %d 项：", r.Overwritten}, {"已跳过 %d 项（原本就有，保持原样）：", r.Skipped},
		{"可能不完整 %d 项（请检查后处理）：", r.Incomplete},
	} {
		if n := len(group.files); n > 0 {
			fmt.Fprintf(c.stdout, group.say+"\n  %s\n", n, strings.Join(group.files, "\n  "))
		}
	}
}

var plainRe = regexp.MustCompile(`^[A-Za-z0-9_./:@+-]+$`)

// quote 让 s 贴进 shell 后仍是原样的一个参数。
func quote(s string) string {
	if plainRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
