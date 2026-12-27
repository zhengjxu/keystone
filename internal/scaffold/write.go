package scaffold

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// errPartial 附在写到一半失败的错误上。
var errPartial = errors.New("内容可能不完整，请检查后处理")

// 供测试模拟写入与关闭失败，以及在写入途中改动现场。
var (
	writeAt   = (*os.File).WriteAt
	closeFile = (*os.File).Close
)

// write 依次写入各项，出错即停。它只新建，或者就地改写预检时见过的那个文件，从不删除。
func (p *plan) write() (r Result, err error) {
	for _, it := range p.items {
		done := &r.Created
		switch {
		case it.keep:
			done = &r.Skipped
		case it.link:
			err = p.link(it.path)
		default:
			if it.was != nil {
				done = &r.Overwritten
			}
			err = p.file(it)
		}
		if err != nil {
			if errors.Is(err, errPartial) {
				r.Incomplete = append(r.Incomplete, it.path)
			}
			return r, fmt.Errorf("写入 %s 失败: %w", it.path, err)
		}
		*done = append(*done, it.path)
	}
	return r, nil
}

// file 新建或就地改写一个文件；改写失败时尽量写回原文。
func (p *plan) file(it item) error {
	dir, err := enter(p.root, path.Dir(it.path))
	if err != nil {
		return err
	}
	defer dir.Close()
	mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL // 预检之后才冒出来的文件不碰
	if it.was != nil {
		mode = os.O_RDWR
	}
	f, err := dir.OpenFile(path.Base(it.path), mode, 0o644)
	if err != nil {
		return err
	}
	var old []byte
	if it.was != nil {
		if old, err = original(f, it.was); err != nil {
			f.Close()
			return err
		}
	}
	err = replace(f, it.text)
	restored := false
	if err != nil && it.was != nil {
		if undo := replace(f, old); undo != nil {
			err = fmt.Errorf("%w；原文也没能写回: %w", err, undo)
		} else {
			restored = true
		}
	}
	if closed := closeFile(f); closed != nil { // 有的文件系统关闭时才报告没写进去，写回的原文也不算数
		restored = false
		if err == nil {
			err = closed
		} else {
			err = fmt.Errorf("%w；关闭时又出错: %w", err, closed)
		}
	}
	switch {
	case err == nil:
		return nil
	case restored:
		return fmt.Errorf("%w；已写回原文", err)
	}
	return fmt.Errorf("%w；%w", err, errPartial)
}

// original 读出要覆盖的原文，并确认打开的就是预检时见过的那个文件，也没有多出硬链接。
func original(f *os.File, was fs.FileInfo) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, was) {
		return nil, errors.New("它在初始化期间被换掉了，没有覆盖")
	}
	if shared(info) {
		return nil, errors.New("它在初始化期间多了硬链接，没有覆盖")
	}
	return io.ReadAll(f)
}

// replace 把文件内容换成 text。先写后截断，磁盘写满时原文还能写回。
func replace(f *os.File, text []byte) error {
	if _, err := writeAt(f, text, 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(text)))
}

// enter 从 root 逐级进入 name，缺少的目录就新建。每一级都确认打开的正是那个真正的目录，不跟随软链。
func enter(root *os.Root, name string) (*os.Root, error) {
	dir, err := root.OpenRoot(".")
	if err != nil || name == "." {
		return dir, err
	}
	for _, part := range strings.Split(name, "/") {
		outer := dir
		dir, err = step(outer, part)
		outer.Close()
		if err != nil {
			return nil, err
		}
	}
	return dir, nil
}

func step(outer *os.Root, name string) (*os.Root, error) {
	if err := outer.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := outer.Lstat(name)
	if err != nil {
		return nil, err
	}
	dir, err := outer.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	held, err := dir.Stat(".")
	if err == nil && !os.SameFile(held, info) {
		err = fmt.Errorf("目录 %s 在初始化期间被换掉了", name)
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

// link 新建指向 AGENTS.md 的软链。Go 1.24 的 os.Root 不能建软链，只能按路径新建，所以前后都确认路径还是这个仓库。
func (p *plan) link(name string) error {
	if err := p.steady(); err != nil {
		return err
	}
	if err := os.Symlink(entryDoc, filepath.Join(p.dir, name)); err != nil {
		return err
	}
	return p.steady()
}

func (p *plan) steady() error {
	held, err := p.root.Stat(".")
	if err != nil {
		return err
	}
	if now, err := os.Lstat(p.dir); err != nil || !os.SameFile(held, now) {
		return fmt.Errorf("仓库目录 %s 在初始化期间被换掉了，请核实", p.dir)
	}
	return nil
}
