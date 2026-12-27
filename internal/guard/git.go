package guard

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// gitQuery 是允许向 git 发出的查询，都不改动仓库。
type gitQuery int

const (
	listTracked gitQuery = iota + 1
	listIgnored          // 从输入的路径里挑出被忽略的
)

var gitArgs = map[gitQuery][]string{
	listTracked: {"ls-files", "-z"},
	listIgnored: {"check-ignore", "-z", "--stdin"},
}

// git 是本包唯一启动子进程的地方，只发出 gitArgs 里登记的查询。
func git(ctx context.Context, dir string, query gitQuery, input string) (string, error) {
	args, ok := gitArgs[query]
	if !ok {
		return "", fmt.Errorf("没有登记的 git 查询: %d", query)
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = gitEnv(dir)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if query == listIgnored && exit.ExitCode() == 1 {
			return "", nil // 一个都没被忽略
		}
		if why, _, _ := strings.Cut(trim(string(exit.Stderr)), "\n"); why != "" {
			err = errors.New(why)
		}
	}
	return string(out), err
}

// gitEnv 返回查询仓库 dir 用的环境：沿用调用者的，提交钩子里才看得到即将提交的索引；
// 会让 git 查到别的仓库，或者写文件、联网、启动后台进程的设置一律关掉。
func gitEnv(dir string) []string {
	elsewhere := []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_SUPER_PREFIX"}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		key, value, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(key, "GIT_TRACE") || slices.Contains(elsewhere, key) || key == "GIT_INDEX_FILE" && foreignIndex(dir, value)
	})
	return append(env,
		"GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0", // 设为 0 才盖得过全局配置里的 trace2
		"GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
}

// foreignIndex 判断调用者给出的索引是否不属于仓库 dir。
func foreignIndex(dir, index string) bool {
	own, _ := os.Stat(gitDir(dir + "/.git"))
	other := func(name string) bool {
		info, _ := os.Stat(name)
		return !os.SameFile(info, own)
	}
	if !filepath.IsAbs(index) {
		index = dir + "/" + index // git -C 之后才解析它
	}
	index, err := filepath.EvalSymlinks(index)
	if err != nil {
		return true // 多半是调用者仓库里的相对路径；git 会当成空索引，什么也查不出来
	}
	// 调用者在别的仓库里。git commit 触发的钩子通常没有 GIT_DIR，就看当前目录
	if caller := os.Getenv("GIT_DIR"); caller != "" {
		if other(gitDir(caller)) {
			return true
		}
	} else if caller = gitDir(".git"); caller != "" && other(caller) {
		return true
	}
	// 索引放在别的仓库的 git 目录里，不论多深；钩子可能先 cd 进了子仓
	for home := filepath.Dir(index); ; home = filepath.Dir(home) {
		has := func(name string) bool {
			_, err := os.Lstat(home + "/" + name)
			return err == nil
		}
		if has("HEAD") && (has("objects") || has("commondir")) { // worktree 的 git 目录里只有 commondir
			return other(home)
		}
		if home == filepath.Dir(home) {
			return false
		}
	}
}

// gitDir 返回 entry 所指的 git 目录，entry 是某个 .git 或 GIT_DIR 的值；认不出时为空。
// worktree 与子模块的 .git 是普通文件，写着 gitdir: 去处。只经它所在目录的句柄读取，软链通到外面就打不开。
func gitDir(entry string) string {
	if info, err := os.Stat(entry); err != nil {
		return ""
	} else if info.IsDir() {
		return entry
	}
	dir, base := filepath.Split(entry) // 不用 filepath.Dir：它按文字消去 ..，跟在软链后面时会指到别处
	root, err := os.OpenRoot(cmp.Or(dir, "."))
	if err != nil {
		return ""
	}
	defer root.Close()
	text, _ := readFile(root.FS(), base)
	target, ok := strings.CutPrefix(trim(string(text)), "gitdir:")
	target = trim(target)
	if !ok || target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = dir + target
	}
	return target
}

// git 发出查询并返回结果里的各个路径。不是 git 仓库时为空；是却查不了时提醒一次，结果当作空。
func (c *checker) git(ctx context.Context, query gitQuery, input string) []string {
	if _, err := c.root.Lstat(".git"); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var out string
	_, err := c.stat(".git") // 软链通到仓外、成环或失效时不启动 git，它会照样跟过去读
	if err == nil {
		out, err = git(ctx, c.dir, query, input)
	}
	if err != nil && !c.noGit {
		c.noGit = true
		c.warn("git-unavailable", ".git", "git 不可用，无法得知哪些文件已入库、哪些目录被忽略，结果可能不准: %v", err)
	}
	if err != nil {
		return nil
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}
