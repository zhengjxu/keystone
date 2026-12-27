package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// load 用给定内容作配置文件，经仓库默认位置读取。
func load(t *testing.T, text string) (Config, error) {
	t.Helper()
	root, err := os.OpenRoot(repo(t, files{configName: text}))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	return Load(root, "")
}

func TestConfigOverridesThenExtends(t *testing.T) {
	// extra_ 写在前面还是后面都一样，重复项只留一份
	for _, text := range []string{
		`{"extra_allowed_docs_subdirs":["b","a","b"],"allowed_docs_subdirs":["a","c"]}`,
		`{"allowed_docs_subdirs":["a","c"],"extra_allowed_docs_subdirs":["b","a","b"]}`,
	} {
		if cfg, err := load(t, text); err != nil || !slices.Equal(cfg.docsDirs, []string{"a", "c", "b"}) {
			t.Errorf("%s: 得到 %q %v", text, cfg.docsDirs, err)
		}
	}
	cfg, err := load(t, `{"require_harness_symlinks":false,"docs_max_depth":0,"core_warn_ratio":0.5,"readme_max_lines":7,"extra_archive_paths":["docs/x.md"],
		"contracts_banned_fenced_patterns":[],"extra_contracts_banned_fenced_patterns":["^a","^a"],
		"banned_active_patterns":["x",{"pattern":"x"},{"pattern":"x","reason":"y"},{"pattern":"a\u0000b","reason":"c"}],"extra_banned_active_patterns":["x",{"reason":"y","pattern":"x"},{"pattern":"a","reason":"b\u0000c"}],
		"tree_indexed_dirs":["tools"],"extra_tree_indexed_dirs":["tools","Resources"],"$schema":1,"_note":[null],"_":0}`)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.requireHarness || cfg.docsDepth != 0 || cfg.core.warn != 0.5 || cfg.readme.lines != 7 || !slices.Equal(cfg.archivePaths, []string{"docs/x.md"}) || len(cfg.contractsCode) != 1 {
		t.Errorf("没有按配置覆盖: %+v", cfg)
	}
	if len(cfg.banned) != 5 || cfg.banned[2].reason != "y" {
		t.Errorf("禁用说法写法完全相同才算重复，与键的顺序无关: %+v", cfg.banned)
	}
	if want := []string{"tools", "Resources"}; !slices.Equal(cfg.treeDirs, want) {
		t.Errorf("逐个文件登记的目录 = %q，应为 %q", cfg.treeDirs, want)
	}
	if again := defaults(); len(again.contractsCode) != len(declarations) || again.docsDepth != 2 {
		t.Error("读取配置不应影响默认值")
	}
}

func TestConfigErrors(t *testing.T) {
	for text, want := range map[string]string{
		"\xff{}": "UTF-8", "\uFEFF{}": "BOM", "{": "JSON 语法错误", "": "JSON 语法错误", "{} {}": "JSON 语法错误", "[]": "顶层应为对象", "null": "顶层应为对象",
		`{"agents_max_lines":"300"}`:                                    `agents_max_lines 应为整数，实际是 "300"`,
		`{"agents_max_lines":"` + strings.Repeat("长", 99) + `"}`:        `实际是 "` + strings.Repeat("长", 59) + "…",
		`{"agents_max_linse":1}`:                                        `不认识的键 "agents_max_linse"`,
		`{"DOCS_MAX_DEPTH":9}`:                                          "不认识的键",
		`{"extra_nope":[]}`:                                             "不认识的键",
		`{"extra_docs_max_depth":1}`:                                    "不认识的键",
		`{"extra_$x":[]}`:                                               "不认识的键",
		`{"":1}`:                                                        "不认识的键",
		`{"extra_tree_indexed_dirs":1}`:                                 "应为数组",
		`{"banned_active_patterns":[{"pattern":""}]}`:                   "缺少 pattern",
		`{"banned_active_patterns":[null]}`:                             "应为字符串",
		`{"agents_max_lines":1.5}`:                                      "应为整数",
		`{"agents_max_lines":null}`:                                     "应为整数，实际是 null",
		`{"agents_max_lines":true}`:                                     "应为整数",
		`{"core_warn_ratio":"0.8"}`:                                     "应为数字",
		`{"require_harness_symlinks":1}`:                                "应为布尔值 true 或 false",
		`{"archive_paths":"docs/x.md"}`:                                 "应为数组",
		`{"archive_paths":null}`:                                        "应为数组",
		`{"extra_archive_paths":["a",2]}`:                               "extra_archive_paths 的第 2 项应为字符串，实际是 2",
		`{"archive_paths":[null]}`:                                      "应为字符串",
		`{"banned_active_patterns":["(?=x)"]}`:                          "RE2",
		`{"contracts_banned_fenced_patterns":["("]}`:                    "RE2",
		`{"banned_active_patterns":[{"reason":"x"}]}`:                   "缺少 pattern",
		`{"banned_active_patterns":[{"pattern":3}]}`:                    "pattern 应为字符串",
		`{"banned_active_patterns":[{"pattern":null}]}`:                 "pattern 应为字符串",
		`{"banned_active_patterns":[3]}`:                                "应为字符串",
		`{"extra_banned_active_patterns":[{"pattern":"x","reason":1}]}`: "reason 应为字符串",
	} {
		if _, err := load(t, text); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), configName) {
			t.Errorf("%q: 得到 %v，应提到 %s", text, err, want)
		}
	}
}

func TestConfigFile(t *testing.T) {
	dir := repo(t, files{configName: "{", "ok.json": `{"docs_max_depth":5}`})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if cfg, err := Load(root, dir+"/ok.json"); err != nil || cfg.docsDepth != 5 {
		t.Errorf("指定了配置文件就只看它: %v %v", cfg.docsDepth, err)
	}
	// 路径里有软链加 .. 时，读的是软链那头的文件
	put(t, dir+"/a/b/x", "")
	put(t, dir+"/a/cfg.json", `{"docs_max_depth":7}`)
	put(t, dir+"/cfg.json", `{"docs_max_depth":8}`)
	put(t, dir+"/jump", "->a/b")
	if cfg, err := Load(root, dir+"/jump/../cfg.json"); err != nil || cfg.docsDepth != 7 {
		t.Errorf("读错了配置文件: %v %v", cfg.docsDepth, err)
	}
	// 与 Python 一样，.. 前面的目录可以不存在
	t.Chdir(dir)
	for _, name := range []string{dir + "/missing/../cfg.json", "missing/../cfg.json", "a/b/../../cfg.json"} {
		if cfg, err := Load(root, name); err != nil || cfg.docsDepth != 8 {
			t.Errorf("%s: 读错了配置文件: %v %v", name, cfg.docsDepth, err)
		}
	}
	put(t, dir+"/loop", "->loop/x")
	for _, name := range []string{"missing/cfg.json", "loop/../cfg.json", "docs", "ok.json/x", "../no.json"} {
		if _, err := Load(root, name); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: 应为配置有误，得到 %v", name, err)
		}
	}
	if _, err := Load(root, dir+"/no.json"); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "no.json") {
		t.Errorf("指定的配置文件不存在应报错，得到 %v", err)
	}
	os.Remove(dir + "/" + configName)
	if cfg, err := Load(root, ""); err != nil || cfg.docsDepth != 2 {
		t.Errorf("没有配置文件就用默认值: %v %v", cfg.docsDepth, err)
	}
	// 在那里却读不了，不能悄悄改用默认值
	for _, target := range []string{"->no.json", "->docs", "->../out.md", "->{box}/out.md", "->" + configName, "->docs/TREE.md/x"} {
		put(t, dir+"/"+configName, strings.Replace(target, "{box}", filepath.Dir(dir), 1))
		if _, err := Load(root, ""); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: 应为配置有误，得到 %v", target, err)
		}
		os.Remove(dir + "/" + configName)
	}
}

// 每组内的写法算同一个值，组与组之间都不同；与 Python 先解析再 json.dumps(sort_keys=True) 的结果一致。
// 权限、磁盘之类的故障不是配置有误；路径写错、成环、越出仓库才是。
func TestSystemFault(t *testing.T) {
	for err, want := range map[error]bool{
		nil: false, fs.ErrNotExist: false, errLoop: false, errors.New("path escapes from parent"): false,
		syscall.ENOENT: false, syscall.ENOTDIR: false, syscall.ELOOP: false,
		syscall.EACCES: true, syscall.EPERM: true, syscall.EIO: true, syscall.EMFILE: true, syscall.ENAMETOOLONG: true,
	} {
		wrapped := err
		if err != nil {
			wrapped = fmt.Errorf("外层: %w", &fs.PathError{Op: "open", Path: configName, Err: err})
		}
		if got := systemFault(wrapped); got != want {
			t.Errorf("%v: 得到 %v", wrapped, got)
		}
	}
	root, err := os.OpenRoot(repo(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := Load(root, strings.Repeat("x", 300)); err == nil || errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "无法读取配置文件") { // 名字太长，系统拒绝
		t.Errorf("得到 %v", err)
	}
}

func TestCanonical(t *testing.T) {
	seen := map[string]string{}
	for _, group := range [][]string{
		{"9007199254740992"}, {"9007199254740993"}, {"9007199254740992.0", "9007199254740993.0"},
		{"0", "-0"}, {"0.0", "0e5", "1e-999"}, {"-0.0"}, {"1"}, {"1.0", "1.00", "1e0", "10E-1"}, {"100"}, {"1e2", "100.0"}, {`"1e+02"`},
		{"1e999", "2E+999"}, {"-1e999"}, {`"1e999"`}, {"0.1", "0.10000000000000001"},
		{"true"}, {"null"}, {`"null"`}, {`"A"`, `"\u0041"`}, {"[1,2]", " [ 1 , 2 ] "}, {"[2,1]"}, {"[1.0,2]", "[1.00,2]"},
		{`{"a":1,"b":{"c":1.0,"d":2}}`, `{"b":{"d":2,"c":1.00},"a":1}`, `{"a":0,"b":{"d":2,"c":1e0},"a":1}`}, {`{"a":1,"b":{"c":1,"d":2}}`},
	} {
		first, _ := canonical(json.RawMessage(group[0]))
		for _, text := range group {
			if got, err := canonical(json.RawMessage(text)); err != nil || got != first {
				t.Errorf("%s: 得到 %s %v，应与 %s 相同", text, got, err, group[0])
			}
		}
		if other, dup := seen[first]; dup {
			t.Errorf("%s 与 %s 不该相同", group[0], other)
		}
		seen[first] = group[0]
	}
	if _, err := canonical(json.RawMessage("{")); err == nil {
		t.Error("解析不了应报错")
	}
}
