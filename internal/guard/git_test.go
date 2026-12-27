package guard

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitRepo 是把全部文件都加入索引的 repo；files 给出 .git 时照用，不再初始化。先清掉 GIT_ 开头的环境变量，在提交钩子里跑测试时才不会动到真仓库的索引。
func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	for _, kv := range os.Environ() {
		if key, _, _ := strings.Cut(kv, "="); strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, "") // 测试结束时恢复
			os.Unsetenv(key)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := repo(t, files)
	if _, broken := files[".git"]; !broken {
		runGit(t, dir, "init", "-q")
		runGit(t, dir, "add", "-Af", ".")
	}
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestTracked(t *testing.T) {
	bad := files{
		".env": "", "src/.env.local": "", "src/.env.prod": "", "src/.env.example": "",
		"src/a.sqlite": "", "src/中文.log": "", "src/.DS_Store": "", "src/log": "",
		"src/run.lock": "", "src/yarn.lock": "", "other/x": "",
	}
	want := "root-file .env\ntracked-artifact src/.DS_Store\ntracked-artifact src/a.sqlite\ntracked-artifact src/中文.log\n" +
		"tracked-lock src/run.lock\ntracked-secret .env\ntracked-secret src/.env.local\ntracked-secret src/.env.prod"
	dir := gitRepo(t, bad)
	if got := brief(check(t, dir)); got != want {
		t.Errorf("得到:\n%s\n应为:\n%s", got, want)
	}
	os.RemoveAll(dir + "/src") // 从磁盘上删掉不等于从索引里移走
	if got := brief(check(t, dir)); !strings.Contains(got, "tracked-secret src/.env.local") {
		t.Errorf("得到:\n%s", got)
	}
	if got := brief(check(t, repo(t, bad))); got != "" {
		t.Errorf("没有入库就不该报告，得到:\n%s", got)
	}

	bad[configName] = `{"allowed_root_dirs":["src"],"forbidden_tracked_suffixes":[],"forbidden_tracked_names":["log"],"extra_forbidden_env_exceptions":[".env.prod"],"extra_forbidden_lock_exceptions":["run.lock"]}`
	want = "root-dir docs\nroot-dir other\nroot-file .env\ntracked-secret src/.env.local\ntracked-secret src/log"
	if got := brief(check(t, gitRepo(t, bad))); got != want {
		t.Errorf("改过配置后得到:\n%s\n应为:\n%s", got, want)
	}
}

// 根目录名单不管被忽略的目录，除非里面有文件已入库；已报告的目录不再逐个文件重复。
func TestIgnoredRootDirs(t *testing.T) {
	all := files{"out/a": "", "tmp/a": "", "tmp/b": "", "gen/c.txt": "", ".gitignore": "/out/\ngen/\n",
		configName: `{"allowed_root_dirs":["docs"],"extra_tree_indexed_dirs":["gen"]}`}
	dir := gitRepo(t, all)
	const tracked = "root-dir gen\nroot-dir out\nroot-dir tmp"
	if got := brief(check(t, dir)); got != tracked {
		t.Errorf("强制入库: 得到:\n%s", got)
	}
	runGit(t, dir, "rm", "-rq", "--cached", ".")
	if got := brief(check(t, dir)); got != "root-dir gen/c.txt\nroot-dir tmp" {
		t.Errorf("没有入库: 得到:\n%s", got)
	}
	os.RemoveAll(dir + "/tmp") // 剩下的都被忽略或都没被忽略，git 的退出码不同
	if got := brief(check(t, dir)); got != "root-dir gen/c.txt" {
		t.Errorf("全部被忽略: 得到:\n%s", got)
	}
	os.Remove(dir + "/.gitignore")
	if got := brief(check(t, dir)); !strings.HasPrefix(got, "root-dir gen\nroot-dir out\n") || strings.Contains(got, "警告") {
		t.Errorf("全没被忽略: 得到:\n%s", got)
	}
}

// 查不了 git 只提醒，不影响其他规则。
func TestGitUnavailable(t *testing.T) {
	const want = "broken-link docs/CORE.md:1\nroot-dir tmp\n警告 git-unavailable .git"
	core := files{"docs/CORE.md": "[a](no.md)", "tmp/x": "", configName: `{"allowed_root_dirs":["docs"]}`} // 两次查询都失败，只提醒一次
	broken := repo(t, core)
	put(t, broken+"/.git", "gitdir: /no/such\n")
	r := check(t, broken)
	if got := brief(r); got != want || !strings.Contains(r.Warnings[0].Message, "/no/such") {
		t.Errorf("仓库损坏: 应带上 git 自己的说明，得到 %+v", r)
	}
	dir := gitRepo(t, core)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(bin+"/git", []byte("#!/bin/sh\ncase \"$*\" in *check-ignore*) echo 坏了 >&2; exit 128; esac\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := check(t, dir); brief(r) != want || !strings.Contains(r.Warnings[0].Message, "坏了") {
		t.Errorf("只有第二次查询失败: 得到 %+v", r)
	}
	os.Remove(bin + "/git")
	if got := brief(check(t, dir)); got != want {
		t.Errorf("没有安装 git: 得到:\n%s", got)
	}
}

// .git 坏了要提醒，不能当成没有，更不能查到上级仓库去。
func TestBrokenGitNeverFallsBackToParent(t *testing.T) {
	for _, target := range []string{"->none", "->.git", ""} {
		dir := gitRepo(t, files{"a.log": "", ".git": target})
		box := filepath.Dir(dir)
		runGit(t, box, "init", "-q")
		runGit(t, box, "add", "-f", "repo/a.log")
		if got := brief(check(t, dir)); got != "root-file a.log\n警告 git-unavailable .git" {
			t.Errorf(".git %s: 得到:\n%s", target, got)
		}
		os.Remove(dir + "/.git")
		if got := brief(check(t, dir)); got != "root-file a.log" {
			t.Errorf("没有 .git: 得到:\n%s", got)
		}
	}
}

// withWorktree 是一个仓库与它的 worktree，worktree 里多入库了 src/tree.log。
func withWorktree(t *testing.T) (dir, tree string) {
	t.Helper()
	dir = gitRepo(t, files{"src/a.log": ""})
	tree = filepath.Dir(dir) + "/tree"
	runGit(t, dir, "-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "x")
	runGit(t, dir, "worktree", "add", "-q", tree)
	put(t, tree+"/src/tree.log", "")
	runGit(t, tree, "add", "-f", ".")
	return dir, tree
}

// 在别的仓库的钩子里检查时，只看目标仓库自己的索引；目标的 .git 坏了要提醒，不能拿调用者的索引顶替。
func TestCallersRepoIsIgnored(t *testing.T) {
	parent, tree := withWorktree(t)
	child := gitRepo(t, files{"src/b.log": ""})
	broken := gitRepo(t, files{"src/b.log": "", ".git": "->none"})
	put(t, parent+"/.git/indices/x", "")
	put(t, filepath.Dir(parent)+"/link", "->repo/.git")
	put(t, filepath.Dir(parent)+"/file.idx", "->repo/.git/indices/deep.idx")
	runGit(t, parent, "read-tree", "--index-output="+parent+"/hook.idx", "HEAD")
	runGit(t, parent, "read-tree", "--index-output="+parent+"/.git/indices/deep.idx", "HEAD")
	for _, env := range []map[string]string{
		{},
		{"GIT_DIR": parent + "/.git"},
		{"GIT_DIR": ".git", "GIT_INDEX_FILE": ".git/index"},
		{"GIT_INDEX_FILE": ".git/index"},                      // git commit 给钩子的就是这样，没有 GIT_DIR
		{"GIT_INDEX_FILE": parent + "/.git/index"},            // git commit -a
		{"GIT_INDEX_FILE": parent + "/.git/indices/deep.idx"}, // 放得更深也认得出是谁的
		{"GIT_INDEX_FILE": filepath.Dir(parent) + "/link/indices/deep.idx"},
		{"GIT_INDEX_FILE": filepath.Dir(parent) + "/file.idx"},
		{"GIT_INDEX_FILE": "hook.idx"},
		{"GIT_INDEX_FILE": parent + "/hook.idx"},
		{"GIT_DIR": parent + "/.git", "GIT_INDEX_FILE": parent + "/hook.idx", "GIT_WORK_TREE": parent, "GIT_COMMON_DIR": parent + "/.git",
			"GIT_OBJECT_DIRECTORY": parent + "/.git/objects", "GIT_ALTERNATE_OBJECT_DIRECTORIES": parent + "/.git/objects", "GIT_NAMESPACE": "x", "GIT_SUPER_PREFIX": "x/"},
	} {
		for _, cwd := range []string{parent, "目标"} {
			if index := env["GIT_INDEX_FILE"]; cwd != parent && (env["GIT_DIR"] == ".git" || strings.HasSuffix(index, "/hook.idx") && env["GIT_DIR"] == "") {
				continue // 相对的 GIT_DIR 换了目录就指向目标；自定义的索引换了目录就看不出属于谁
			}
			for dir, want := range map[string]string{child: "tracked-artifact src/b.log", broken: "警告 git-unavailable .git", tree: "tracked-artifact src/a.log\ntracked-artifact src/tree.log"} {
				t.Run("", func(t *testing.T) {
					t.Chdir(strings.Replace(cwd, "目标", dir, 1))
					for key, value := range env {
						t.Setenv(key, value)
					}
					if got := brief(check(t, dir)); got != want {
						t.Errorf("%v 在 %s 检查 %s: 得到:\n%s\n应为:\n%s", env, cwd, dir, got, want)
					}
				})
			}
		}
	}
}

// 在自己仓库的提交钩子里，看到的是即将提交的索引。
func TestStagedIndexIsUsed(t *testing.T) {
	dir, tree := withWorktree(t)
	box := filepath.Dir(dir)
	put(t, box+"/link", "->repo/.git")
	os.Remove(tree + "/.git")
	put(t, tree+"/.git", "gitdir: ../repo/.git/worktrees/tree\n") // 子模块写的就是相对路径
	put(t, box+"/jump", "->tree/src")
	put(t, box+"/HEAD", "") // 只有 HEAD 不算 git 目录
	put(t, dir+"/.git/indices/x", "")
	put(t, dir+"/.git/worktrees/tree/indices/x", "")
	put(t, tree+"/src/staged.log", "")
	put(t, dir+"/src/staged.log", "")
	for _, c := range []struct{ cwd, dir, gitDir, index string }{
		{dir, dir, "", ".git/next-index-1.lock"},
		{dir, dir, "", dir + "/.git/next-index-2.lock"},
		{dir, dir, "", box + "/1.idx"},
		{dir, dir, ".git", box + "/2.idx"},
		{dir, dir, box + "/link", box + "/3.idx"},
		{tree, tree, dir + "/.git/worktrees/tree", dir + "/.git/worktrees/tree/index.lock.1"},
		{tree, tree, dir + "/.git/worktrees/tree", box + "/4.idx"},
		{tree, tree, "", box + "/5.idx"},
		{box, tree, dir + "/.git/worktrees/tree", box + "/6.idx"},
		{tree, tree, ".git", dir + "/.git/worktrees/tree/index.lock.2"}, // GIT_DIR 也可以是 worktree 的 .git 文件
		{tree, tree, tree + "/.git", dir + "/.git/worktrees/tree/index.lock.3"},
		{box, tree, "tree/.git", box + "/9.idx"},
		{tree, tree, box + "/jump/../.git", dir + "/.git/worktrees/tree/index.lock.4"}, // 先跟过软链再退回，是 tree/.git
		{dir, dir, "", ".git/indices/1.idx"},
		{box, dir, "", dir + "/.git/indices/2.idx"},
		{box, dir, "", box + "/link/indices/3.idx"},
		{tree, tree, "", dir + "/.git/worktrees/tree/indices/4.idx"},
		{box, dir, "repo/.git", box + "/7.idx"},
		{box, dir, "", box + "/8.idx"},
	} {
		t.Run("", func(t *testing.T) {
			t.Chdir(c.cwd)
			t.Setenv("GIT_INDEX_FILE", c.index)
			runGit(t, c.dir, "add", "-f", "src/staged.log")
			if c.gitDir != "" {
				t.Setenv("GIT_DIR", c.gitDir)
			}
			if got := brief(check(t, c.dir)); got != "tracked-artifact src/staged.log" {
				t.Errorf("%+v: 得到:\n%s", c, got)
			}
		})
	}
}

// 调用者打开了 git 的跟踪日志与文件监视，检查也不能因此写进仓库。
func TestGitSideEffectsAreOff(t *testing.T) {
	dir := gitRepo(t, files{"src/a.log": "", "tmp/x": "", "docs/PROGRESS.md": "git show 1111111:a", configName: `{"allowed_root_dirs":["docs","src"]}`}) // 四种查询都会用到
	box := filepath.Dir(dir)
	runGit(t, dir, "config", "core.fsmonitor", "true")
	put(t, box+"/gitconfig", "[trace2]\n\tperfTarget = "+dir+"/.git/perf.log\n")
	t.Setenv("GIT_CONFIG_GLOBAL", box+"/gitconfig")
	t.Setenv("GIT_TRACE", dir+"/.git/trace.log")
	t.Setenv("GIT_TRACE_SETUP", dir+"/setup.log")
	t.Setenv("GIT_TRACE2_EVENT", dir+"/.git")
	before := snapshot(t, box)
	if got := brief(check(t, dir)); got != "root-dir tmp\ntracked-artifact src/a.log\nunknown-commit docs/PROGRESS.md:1" {
		t.Errorf("得到:\n%s", got)
	}
	if after := snapshot(t, box); !maps.Equal(before, after) {
		t.Errorf("检查改动了文件\n之前 %v\n之后 %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// 用假的 git 核对参数与环境：沿用提交钩子给的索引，其余设置都收紧；没有登记的查询不启动它。
func TestGitCall(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/git", []byte("#!/bin/sh\n: > \"$0.ran\"\nIFS= read -r line\nprintf '%s|' \"$@\" \"$line\" $GIT_NO_LAZY_FETCH $GIT_OPTIONAL_LOCKS $GIT_CEILING_DIRECTORIES $GIT_INDEX_FILE $GIT_TRACE\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GIT_NO_LAZY_FETCH", "0")
	t.Setenv("GIT_INDEX_FILE", bin+"/git") // 只要有这个文件就行
	t.Setenv("GIT_TRACE", "1")
	for _, query := range []gitQuery{0, 99} {
		if _, err := git(t.Context(), "/some/repo", query, ""); err == nil {
			t.Errorf("查询 %d 没有登记，应报错", query)
		}
	}
	if _, err := os.Stat(bin + "/git.ran"); err == nil {
		t.Error("没有登记的查询不该启动 git")
	}
	for query, args := range map[gitQuery]string{listTracked: "ls-files|-z", listIgnored: "check-ignore|-z|--stdin", isShallow: "rev-parse|--is-shallow-repository", findObjects: "cat-file|--batch-check"} {
		got, err := git(t.Context(), "/some/repo", query, "输入\n")
		if want := "-C|/some/repo|-c|core.fsmonitor=false|" + args + "|输入|1|0|/some|" + bin + "/git|"; err != nil || got != want {
			t.Errorf("得到 %q %v，应为 %q", got, err, want)
		}
	}
}

// worktree 的索引在主仓的 git 目录下面，但不属于主仓。
func TestWorktreeIndexIsForeignToMain(t *testing.T) {
	dir, _ := withWorktree(t)
	t.Chdir(dir)
	t.Setenv("GIT_INDEX_FILE", dir+"/.git/worktrees/tree/index")
	if got := brief(check(t, dir)); got != "tracked-artifact src/a.log" {
		t.Errorf("得到:\n%s", got)
	}
}

// .git 是通到仓外的软链时，自己不读，也不启动 git：git 会跟过去，把别的仓库当成这个仓库。
func TestGitLinkOutsideIsNeverFollowed(t *testing.T) {
	victim := gitRepo(t, files{"src/.env": ""})
	bin := t.TempDir()
	put(t, bin+"/git", "#!/bin/sh\n: > \"$0.ran\"\n")
	if err := os.Chmod(bin+"/git", 0o755); err != nil {
		t.Fatal(err)
	}
	for i, all := range []files{
		{".git": "->../outside.md"}, {".git": "->{box}/outside.md"}, {".git": "->" + victim + "/.git"}, chain(".git", 9, "../../outside.md"),
		{".git": "->none"}, {".git": "->.git"},
	} {
		all["AGENTS.md"] = "[a](no.md)" // 其他规则照常
		dir := gitRepo(t, all)
		put(t, filepath.Dir(dir)+"/outside.md", "gitdir: "+victim+"/.git\n")
		if out, _ := exec.Command("git", "-C", dir, "ls-files").Output(); i < 4 && !strings.Contains(string(out), "src/.env\n") {
			t.Fatalf("%d: 用例失效，git 本该跟过去，得到 %q", i, out)
		}
		if got := gitDir(dir + "/.git"); i != 2 && got != "" {
			t.Errorf("%d: 读了仓外的文件，得到 %q", i, got)
		}
		for _, index := range []string{"", victim + "/.git/index", ".git/index"} {
			for _, path := range []string{os.Getenv("PATH"), bin} {
				t.Run("", func(t *testing.T) {
					t.Chdir(dir)
					t.Setenv("PATH", path)
					if t.Setenv("GIT_INDEX_FILE", index); index == "" {
						os.Unsetenv("GIT_INDEX_FILE")
					}
					if got := brief(check(t, dir)); got != "broken-link AGENTS.md:1\n警告 git-unavailable .git" {
						t.Errorf("%d: 得到:\n%s", i, got)
					}
				})
			}
		}
	}
	if _, err := os.Stat(bin + "/git.ran"); err == nil {
		t.Error("不该启动 git")
	}
}

// 调用者目录的 .git 同样不跟到外面：若读了 outside.md，就会误以为调用者在 victim 里，丢掉暂存的索引。
func TestCallersGitLinkIsNotRead(t *testing.T) {
	victim, dir := gitRepo(t, files{}), gitRepo(t, files{"src/a.go": ""})
	box := filepath.Dir(dir)
	put(t, box+"/outside.md", "gitdir: "+victim+"/.git\n")
	put(t, box+"/caller/.git", "->../outside.md")
	put(t, dir+"/src/staged.log", "")
	t.Chdir(box + "/caller")
	t.Setenv("GIT_INDEX_FILE", box+"/hook.idx")
	runGit(t, dir, "add", "-f", "src/staged.log")
	if got := brief(check(t, dir)); got != "tracked-artifact src/staged.log" {
		t.Errorf("得到:\n%s", got)
	}
}

func TestGitDir(t *testing.T) {
	box := t.TempDir()
	all := files{
		"real/.git/HEAD": "", "abs/.git": "gitdir: {box}/real/.git\n", "rel/.git": "gitdir: ../real/.git\r\n", "bare/.git": "gitdir:x", "in/.git": "->file", "in/file": "gitdir: x",
		"link/.git": "->../real/.git", "out/.git": "->../abs/.git", "loop/.git": "->.git", "none/.git": "->no", "empty/.git": "", "blank/.git": "gitdir: \n", "text/.git": "# gitdir: x", "up/.git": "GITDIR: x",
	}
	for name, text := range all {
		put(t, box+"/"+name, strings.ReplaceAll(text, "{box}", box))
	}
	t.Chdir(box)
	for entry, want := range map[string]string{
		"real/.git": "real/.git", box + "/abs/.git": box + "/real/.git", "rel/.git": "rel/../real/.git", "bare/.git": "bare/x", "in/.git": "in/x",
		"link/.git": "link/.git", // 目录只看元信息，不读里面的内容
		"out/.git":  "", "loop/.git": "", "none/.git": "", "empty/.git": "", "blank/.git": "", "text/.git": "", "up/.git": "", "no/.git": "",
	} {
		if got := gitDir(entry); got != want {
			t.Errorf("%s: 得到 %q，应为 %q", entry, got, want)
		}
	}
	// 软链后面的 .. 不能按文字消去，否则会读到 box/.git
	put(t, box+"/A/HEAD", "")
	put(t, box+"/B/HEAD", "")
	put(t, box+"/.git", "gitdir: B")
	put(t, box+"/tree/.git", "gitdir: ../A")
	put(t, box+"/tree/src/x", "")
	put(t, box+"/jump", "->tree/src")
	want, err := os.Stat(box + "/A")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{box + "/jump/../.git", "jump/../.git"} {
		if got, _ := os.Stat(gitDir(entry)); !os.SameFile(got, want) {
			t.Errorf("%s: 得到 %q，应为 A", entry, gitDir(entry))
		}
	}
	if got := gitDir(".git"); got != "B" {
		t.Errorf("得到 %q，应为 B", got)
	}
}
