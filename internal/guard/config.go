package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

const configName = ".docguard.json"

// Config 是一个仓库的守卫配置，由 Load 得到。
type Config struct {
	requireHarness                                               bool
	harnessLinks                                                 []string
	rootFiles, rootDirs, sourceRoots, twoLevelRoots, ignoredDirs []string
	treeDirs                                                     []string // 其中的每个文件都要登记到 TREE.md
	docsDepth                                                    int
	docsFiles, docsDirs                                          []string
	readme, agents, core, progress                               budget
	readmeBanned                                                 []string
	progressLineBytes, handoffRows                               int
	placeholders                                                 []string
	verifySHAs                                                   bool
	contractsLineBytes, maxSpecs, adrBytes                       int
	adrSync, archivePlacement, siblingLinks, treeStatus          bool
	ideaStatuses, contractsHeadings                              []string
	contractsCode                                                []*regexp.Regexp
	archivePrefixes, archivePaths                                []string
	banned                                                       []bannedText
	trackedSuffixes, trackedNames, envExceptions, lockExceptions []string
}

// budget 是一篇文档的篇幅上限，0 表示不限；用量达到 warn 这一比例时提醒。
type budget struct {
	lines, bytes int
	warn         float64
}

// bannedText 是现行文档里不许再出现的说法。
type bannedText struct {
	re     *regexp.Regexp
	reason string
	key    string // 配置里的原样写法，去重用
}

func defaults() Config {
	return Config{
		requireHarness: true,
		harnessLinks:   []string{"CLAUDE.md", "GEMINI.md"},
		rootFiles: []string{
			"AGENTS.md", "CLAUDE.md", "GEMINI.md", "README.md", ".gitignore", ".gitattributes", ".editorconfig", configName,
			".env.example", ".env.sample", ".env.template", "LICENSE", "LICENSE.md", "Package.swift", "Package.resolved",
			"package.json", "package-lock.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "tsconfig.json",
			"pyproject.toml", "requirements.txt", "uv.lock", "poetry.lock", "Cargo.toml", "Cargo.lock", "go.mod", "go.sum",
			"Gemfile", "Gemfile.lock", "composer.json", "composer.lock", "flake.nix", "flake.lock", "pom.xml",
			"build.gradle", "build.gradle.kts", "CMakeLists.txt", "Makefile", "Dockerfile",
		},
		treeDirs:      []string{"scripts"},
		sourceRoots:   []string{"Sources", "src", "pkg", "cmd", "app", "lib", "Tests", "tests"},
		twoLevelRoots: []string{"Sources"},
		ignoredDirs: []string{
			".git", ".build", ".swiftpm", "node_modules", "dist", "build", "target", ".venv", "venv", "__pycache__",
			".pytest_cache", ".mypy_cache", ".ruff_cache", ".next", ".turbo", "coverage",
		},
		docsDepth:          2,
		docsFiles:          []string{"PROGRESS.md", "TREE.md", "INTERFACE_CONTRACTS.md", "CORE.md", "ARCHITECTURE.md", "IDEAS.md"},
		docsDirs:           []string{"specs", "adr", "runbook", "research", "references", "product-research", "tasks", "archive", "ui"},
		readme:             budget{0, 0, 0.8},
		agents:             budget{150, 12288, 0.8},
		core:               budget{100, 6144, 0.8},
		progress:           budget{300, 16384, 0.8},
		readmeBanned:       []string{"docs/research/", "docs/references/", "docs/archive/"},
		progressLineBytes:  600,
		handoffRows:        8,
		placeholders:       []string{"见提交", "TBD", "TODO(sha)", "<sha>", "待提交", "待补提交", "待填提交"},
		verifySHAs:         true,
		contractsLineBytes: 600,
		maxSpecs:           4,
		adrBytes:           6144,
		adrSync:            true,
		archivePlacement:   true,
		siblingLinks:       true,
		treeStatus:         true,
		ideaStatuses:       []string{"inbox", "assessing", "go", "parked", "killed"},
		contractsHeadings:  []string{"接口变更台账", "Change Ledger", "Changelog"},
		contractsCode:      slices.Clone(declarations),
		archivePrefixes:    []string{"docs/product-research/", "docs/research/", "docs/references/", "docs/archive/"},
		trackedSuffixes: []string{
			".sqlite", ".sqlite3", ".sqlite-wal", ".sqlite-shm", ".sqlite-journal", ".db", ".sock", ".tmp", ".log", ".DS_Store",
		},
		trackedNames:  []string{".env", ".env.local"},
		envExceptions: []string{".env.example", ".env.sample", ".env.template"},
		lockExceptions: []string{
			"Cargo.lock", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "poetry.lock", "uv.lock", "Package.resolved",
			"Gemfile.lock", "composer.lock", "flake.lock",
		},
	}
}

// declarations 认出抄进契约文档的源码声明与建表语句，逐行匹配。
var declarations = []*regexp.Regexp{
	regexp.MustCompile(wordStart + `public` + space + `+(?:protocol|enum|struct|class)` + space),
	regexp.MustCompile(`(?i)` + wordStart + `CREATE` + space + `+TABLE` + wordEnd),
	regexp.MustCompile(wordStart + `export` + space + `+(?:interface|type|class|enum)` + space),
	regexp.MustCompile(`^` + space + `*type` + space + `+[A-Z]` + word + `*` + space + `+(?:struct|interface)` + space + `*\{`),
	regexp.MustCompile(wordStart + `pub` + space + `+(?:struct|enum|trait)` + space),
	regexp.MustCompile(`^` + space + `*@dataclass` + wordEnd),
	regexp.MustCompile(`^` + space + `*class` + space + `+[A-Z]` + word + `*` + space + `*\((?:[^)]*[^)` + words + `])?(?:BaseModel|TypedDict)` + wordEnd),
}

// fields 把配置键对应到字段。
func (c *Config) fields() map[string]any {
	return map[string]any{
		"require_harness_symlinks":         &c.requireHarness,
		"harness_symlinks":                 &c.harnessLinks,
		"allowed_root_files":               &c.rootFiles,
		"allowed_root_dirs":                &c.rootDirs,
		"tree_indexed_dirs":                &c.treeDirs,
		"source_roots":                     &c.sourceRoots,
		"two_level_source_roots":           &c.twoLevelRoots,
		"ignored_dir_names":                &c.ignoredDirs,
		"docs_max_depth":                   &c.docsDepth,
		"allowed_docs_root_files":          &c.docsFiles,
		"allowed_docs_subdirs":             &c.docsDirs,
		"readme_warn_ratio":                &c.readme.warn,
		"readme_max_lines":                 &c.readme.lines,
		"readme_max_bytes":                 &c.readme.bytes,
		"readme_banned_link_prefixes":      &c.readmeBanned,
		"agents_warn_ratio":                &c.agents.warn,
		"agents_max_lines":                 &c.agents.lines,
		"agents_max_bytes":                 &c.agents.bytes,
		"core_warn_ratio":                  &c.core.warn,
		"core_max_lines":                   &c.core.lines,
		"core_max_bytes":                   &c.core.bytes,
		"progress_warn_ratio":              &c.progress.warn,
		"progress_max_lines":               &c.progress.lines,
		"progress_max_bytes":               &c.progress.bytes,
		"progress_max_line_bytes":          &c.progressLineBytes,
		"progress_max_handoff_rows":        &c.handoffRows,
		"progress_banned_placeholders":     &c.placeholders,
		"progress_verify_handoff_shas":     &c.verifySHAs,
		"contracts_max_line_bytes":         &c.contractsLineBytes,
		"max_active_specs":                 &c.maxSpecs,
		"check_adr_index_sync":             &c.adrSync,
		"check_archive_placement":          &c.archivePlacement,
		"check_migratable_relative_links":  &c.siblingLinks,
		"check_tree_status_sync":           &c.treeStatus,
		"ideas_allowed_statuses":           &c.ideaStatuses,
		"contracts_banned_headings":        &c.contractsHeadings,
		"contracts_banned_fenced_patterns": &c.contractsCode,
		"active_adr_max_bytes":             &c.adrBytes,
		"archive_prefixes":                 &c.archivePrefixes,
		"archive_paths":                    &c.archivePaths,
		"banned_active_patterns":           &c.banned,
		"forbidden_tracked_suffixes":       &c.trackedSuffixes,
		"forbidden_tracked_names":          &c.trackedNames,
		"forbidden_env_exceptions":         &c.envExceptions,
		"forbidden_lock_exceptions":        &c.lockExceptions,
	}
}

// ErrConfig 表示配置本身有误，要改了才能检查；Load 的其他错误是权限、磁盘之类的系统故障。
var ErrConfig = errors.New("配置文件有误")

// systemFault 判断 err 是否为读取时的系统故障。路径写错、成环或越出仓库的不算，那是配置有误。
func systemFault(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && !errors.Is(err, fs.ErrNotExist) && errno != syscall.ENOTDIR && errno != syscall.ELOOP
}

// Load 读取守卫配置：config 为空时用仓库根目录的 .docguard.json，没有则全部取默认值。配置有误时返回 ErrConfig。
func Load(root *os.Root, config string) (Config, error) {
	cfg, source := defaults(), config
	var data []byte
	var err error
	if config == "" {
		source = configName
		if _, err := root.Lstat(configName); errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		data, err = readFile(root.FS(), configName)
	} else {
		config, err = absolute(config)
		if err == nil {
			config, err = realPath("", "/", config, map[string]string{})
		}
		if err == nil {
			data, err = readFile(os.DirFS(filepath.Dir(config)), filepath.Base(config))
		}
	}
	if err == nil {
		err = cfg.apply(data)
	}
	if systemFault(err) {
		return Config{}, fmt.Errorf("无法读取配置文件 %s: %w", source, err)
	} else if err != nil {
		return Config{}, fmt.Errorf("%w: %s: %w", ErrConfig, source, err)
	}
	return cfg, nil
}

// apply 用配置文件的内容覆盖默认值；extra_ 开头的键在所有覆盖之后并入对应的列表，与书写顺序无关。
func (c *Config) apply(data []byte) error {
	var values map[string]json.RawMessage // 解到结构体会不区分键名大小写
	var syntax *json.SyntaxError
	switch err := json.Unmarshal(data, &values); {
	case !utf8.Valid(data):
		return errors.New("不是 UTF-8 编码")
	case bytes.HasPrefix(data, []byte("\uFEFF")):
		return errors.New("开头带有 BOM，请另存为不带 BOM 的 UTF-8")
	case errors.As(err, &syntax):
		return fmt.Errorf("JSON 语法错误: %w", err)
	case err != nil, values == nil:
		return errors.New("顶层应为对象")
	}
	fields := c.fields()
	var extras []string
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if strings.HasPrefix(key, "$") || strings.HasPrefix(key, "_") {
			continue // 留给备注与 $schema
		}
		if field, ok := fields[key]; ok {
			if err := set(field, values[key], false); err != nil {
				return fmt.Errorf("%s %w", key, err)
			}
			continue
		}
		name, ok := strings.CutPrefix(key, "extra_")
		switch fields[name].(type) {
		case *[]string, *[]*regexp.Regexp, *[]bannedText:
		default:
			ok = false
		}
		if !ok {
			return fmt.Errorf("不认识的键 %q，请核对拼写；备注请用 $ 或 _ 开头的键", key)
		}
		extras = append(extras, key)
	}
	for _, key := range extras {
		if err := set(fields[strings.TrimPrefix(key, "extra_")], values[key], true); err != nil {
			return fmt.Errorf("%s %w", key, err)
		}
	}
	return nil
}

// set 把 raw 写进 field；extra 表示并入原有列表。
func set(field any, raw json.RawMessage, extra bool) (err error) {
	switch f := field.(type) {
	case *bool:
		*f, err = decode[bool](raw, "布尔值 true 或 false")
	case *int:
		*f, err = decode[int](raw, "整数")
	case *float64:
		*f, err = decode[float64](raw, "数字")
	case *[]string:
		return setList(f, raw, extra, decodeString, func(s string) string { return s })
	case *[]*regexp.Regexp:
		return setList(f, raw, extra, decodeRegexp, (*regexp.Regexp).String)
	case *[]bannedText:
		return setList(f, raw, extra, decodeBanned, func(b bannedText) string { return b.key })
	}
	return err
}

// setList 逐项解析列表；并入原有列表时按 key 去重，保留先出现的。
func setList[T any](list *[]T, raw json.RawMessage, extra bool, one func(json.RawMessage) (T, error), key func(T) string) error {
	items, err := decode[[]json.RawMessage](raw, "数组")
	if err != nil {
		return err
	}
	var out []T
	for i, item := range items {
		v, err := one(item)
		if err != nil {
			return fmt.Errorf("的第 %d 项%w", i+1, err)
		}
		out = append(out, v)
	}
	if extra {
		seen := map[string]bool{}
		out = slices.DeleteFunc(slices.Concat(*list, out), func(v T) bool {
			k := key(v)
			dup := seen[k]
			seen[k] = true
			return dup
		})
	}
	*list = out
	return nil
}

// decode 严格解析一个值。标准库会把 null 当成没有给值，这里算错。
func decode[T any](raw json.RawMessage, want string) (v T, err error) {
	if string(raw) == "null" || json.Unmarshal(raw, &v) != nil {
		return v, fmt.Errorf("应为%s，实际是 %s", want, clip(string(raw)))
	}
	return v, nil
}

func decodeString(raw json.RawMessage) (string, error) { return decode[string](raw, "字符串") }

func decodeRegexp(raw json.RawMessage) (*regexp.Regexp, error) {
	s, err := decodeString(raw)
	if err != nil {
		return nil, err
	}
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, fmt.Errorf("不是可用的正则，须符合 Go RE2 语法（不支持前后查找与反向引用）: %w", err)
	}
	return re, nil
}

// decodeBanned 接受一条正则，或 {"pattern": 正则, "reason": 原因}。
func decodeBanned(raw json.RawMessage) (b bannedText, err error) {
	if b.key, err = canonical(raw); err != nil { // 字符串与对象两种写法不算重复，与 Python 一致
		return b, err
	}
	var item map[string]json.RawMessage
	if json.Unmarshal(raw, &item) != nil || item == nil {
		b.re, err = decodeRegexp(raw)
		return b, err
	}
	if p := string(item["pattern"]); p == "" || p == `""` {
		return b, errors.New("缺少 pattern")
	}
	if b.re, err = decodeRegexp(item["pattern"]); err != nil {
		return b, fmt.Errorf("的 pattern %w", err)
	}
	if item["reason"] != nil {
		if b.reason, err = decodeString(item["reason"]); err != nil {
			return b, fmt.Errorf("的 reason %w", err)
		}
	}
	return b, nil
}

// canonical 把 JSON 换成统一的写法，用来判断两个值是否相同：对象的键已排序，整数保留每一位。
func canonical(raw json.RawMessage) (string, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	out, err := json.Marshal(tidyNumbers(v))
	return string(out), err
}

// tidyNumbers 统一数字的写法。与 Python 一样，1.0 与 1.00 相同，1 与 1.0 不同。
func tidyNumbers(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for key := range v {
			v[key] = tidyNumbers(v[key])
		}
	case []any:
		for i := range v {
			v[i] = tidyNumbers(v[i])
		}
	case json.Number:
		if !strings.ContainsAny(string(v), ".eE") {
			if v == "-0" {
				return json.Number("0")
			}
			return v
		}
		f, err := v.Float64()
		if err != nil { // 超出范围，Python 当作正负无穷
			return json.Number(strconv.FormatFloat(math.Copysign(1, f), 'f', 0, 64) + "e999")
		}
		return json.Number(strconv.FormatFloat(f, 'e', -1, 64))
	}
	return v
}
