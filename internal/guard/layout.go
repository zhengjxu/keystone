package guard

import (
	"context"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

const entryDoc = "AGENTS.md"

// checkHarness 检查各家工具的入口都软链到 AGENTS.md。
func (c *checker) checkHarness() {
	if _, err := c.stat(entryDoc); err != nil && err != errOutside {
		c.fail("harness", entryDoc, 0, "缺少统一入口文件，请新建")
		return
	}
	if !c.cfg.requireHarness {
		return
	}
	for _, name := range c.cfg.harnessLinks {
		info, err := c.root.Lstat(name)
		if err != nil {
			c.fail("harness", name, 0, "应是指向 AGENTS.md 的软链，请运行 ln -s AGENTS.md %s", name)
		} else if info.Mode()&fs.ModeSymlink == 0 {
			c.fail("harness", name, 0, "应是指向 AGENTS.md 的软链，现在是独立的文件；请先把其中内容并入 AGENTS.md 并移走它，再运行 ln -s AGENTS.md %s", name)
		} else if target, err := os.Readlink(c.dir + "/" + name); err != nil || target != entryDoc {
			c.fail("harness", name, 0, "软链指向 %q，应指向 AGENTS.md，请运行 ln -sfn AGENTS.md %s", target, name)
		}
	}
}

// checkLayout 检查文件放对了地方，且没有把密钥与运行产物提交入库。
func (c *checker) checkLayout(ctx context.Context) {
	cfg := c.cfg
	paths, _ := c.git(ctx, listTracked, "")
	tracked := map[string]bool{}
	for _, name := range paths {
		tracked[name] = true
	}
	okDirs := slices.Concat(cfg.rootDirs, cfg.ignoredDirs, []string{".agents", ".claude", ".github"})
	const badDir = "根目录不该有 %s/ 目录；确需新增时，请更新 docs/TREE.md 并加进 .docguard.json 的 extra_allowed_root_dirs"
	var extra []string // 名单之外的根目录
	for _, e := range c.entries {
		name := e.Name()
		switch file := e.Type()&fs.ModeSymlink != 0 || e.Type().IsRegular(); {
		case slices.Contains(cfg.ignoredDirs, name):
		case file && (!strings.HasPrefix(name, ".") || slices.Contains(cfg.rootFiles, name)):
			paths = append(paths, name)
		case e.IsDir() && len(cfg.rootDirs) > 0 && !strings.HasPrefix(name, ".") && !slices.Contains(okDirs, name):
			extra = append(extra, name)
		}
	}
	if len(extra) > 0 {
		ignored, _ := c.git(ctx, listIgnored, strings.Join(extra, "/\x00")+"/\x00")
		for _, name := range extra {
			if !slices.Contains(ignored, name+"/") {
				c.fail("root-dir", name, 0, badDir, name)
				okDirs = append(okDirs, name) // 已报告，不再逐个文件重复
			}
		}
	}
	for _, dir := range slices.Concat([]string{"docs"}, cfg.treeDirs) {
		paths = append(paths, c.walk(path.Clean(dir))...)
	}
	slices.Sort(paths)
	for _, name := range slices.Compact(paths) {
		parts := strings.Split(name, "/")
		top := parts[0]
		if len(parts) == 1 {
			if !slices.Contains(cfg.rootFiles, name) {
				c.fail("root-file", name, 0, "根目录不该有这个文件；文档放 docs/，脚本放 scripts/，确需保留的清单文件请加进 .docguard.json 的 extra_allowed_root_files")
			}
		} else if len(cfg.rootDirs) > 0 && !slices.Contains(okDirs, top) {
			c.fail("root-dir", name, 0, badDir, top)
		}
		if top == "docs" {
			c.checkDocPath(name, parts)
		}
		if tracked[name] {
			c.checkTracked(name, parts[len(parts)-1])
		}
	}
}

func (c *checker) checkDocPath(name string, parts []string) {
	files, dirs := c.cfg.docsFiles, c.cfg.docsDirs
	if strings.ContainsFunc(name, isSpace) {
		c.fail("docs-space", name, 0, "docs/ 下的路径不能含空白，否则索引与链接会有歧义；请改用 - 或 _")
	}
	if len(parts) > c.cfg.docsDepth+1 {
		c.fail("docs-depth", name, 0, "docs/ 最多 %d 层，请往上移", c.cfg.docsDepth)
	}
	if len(parts) == 2 && len(files) > 0 && !slices.Contains(files, parts[1]) {
		c.fail("docs-root-file", name, 0, "docs/ 下只能直接放 %s；其他文档请移进 docs/research/、docs/specs/、docs/tasks/ 等子目录，并登记到 docs/TREE.md", strings.Join(files, "、"))
	}
	if len(parts) > 2 && len(dirs) > 0 && !slices.Contains(dirs, parts[1]) {
		c.fail("docs-subdir", name, 0, "docs/ 下不该有 %s/ 子目录，可用的是 %s；确需新增时请加进 .docguard.json 的 extra_allowed_docs_subdirs", parts[1], strings.Join(dirs, "、"))
	}
}

func (c *checker) checkTracked(name, base string) {
	const fix = "请运行 git rm --cached %q 并加进 .gitignore"
	cfg := c.cfg
	switch {
	case slices.Contains(cfg.trackedNames, base), strings.HasPrefix(base, ".env.") && !slices.Contains(cfg.envExceptions, base):
		c.fail("tracked-secret", name, 0, "密钥或本机配置已提交入库；"+fix+"，泄露过的密钥要作废重发", name)
	case slices.ContainsFunc(cfg.trackedSuffixes, func(s string) bool { return strings.HasSuffix(name, s) }):
		c.fail("tracked-artifact", name, 0, "临时文件或运行产物已提交入库；"+fix, name)
	case strings.HasSuffix(base, ".lock") && !slices.Contains(cfg.lockExceptions, base):
		c.fail("tracked-lock", name, 0, "运行锁文件已提交入库；"+fix+"，若是包管理器的锁文件请加进 .docguard.json 的 extra_forbidden_lock_exceptions", name)
	}
}
