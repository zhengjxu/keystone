//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// calls 是标准库没有开放的系统调用及其标志，都相对目录句柄进行。
// 改名在 macOS 为 renameatx_np（RENAME_SWAP、RENAME_EXCL），在 Linux 为 renameat2（RENAME_EXCHANGE、RENAME_NOREPLACE）；删除为 unlinkat（AT_REMOVEDIR）。
var calls = map[string]struct{ rename, swap, excl, unlink, rmdir uintptr }{
	"darwin/amd64": {488, 2, 4, 472, 0x80}, "darwin/arm64": {488, 2, 4, 472, 0x80},
	"linux/amd64": {316, 2, 1, 263, 0x200}, "linux/arm64": {276, 2, 1, 35, 0x200},
}[runtime.GOOS+"/"+runtime.GOARCH]

var canSwap = calls.rename != 0

// renameSwap 原子对换 dir 下的两个名字，任何时刻两个名字都在。
func renameSwap(dir *os.Root, a, b string) error { return renameAt(dir, a, b, calls.swap) }

// renameNew 把 from 改名为 to；to 已存在时失败，不会覆盖。
func renameNew(dir *os.Root, from, to string) error { return renameAt(dir, from, to, calls.excl) }

// removeDir 删除 dir 下的空目录；软链、文件与非空目录都会失败。标准库的 Root.Remove 先当文件删、又允许多段路径，不能用在这里。
func removeDir(dir *os.Root, name string) error { return removeAt(dir, name, calls.rmdir) }

// removeFile 删除 dir 下的文件或软链本身；目录会失败。
func removeFile(dir *os.Root, name string) error { return removeAt(dir, name, 0) }

func renameAt(dir *os.Root, from, to string, flag uintptr) error {
	a, err := single(from)
	if err != nil {
		return err
	}
	b, err := single(to)
	if err != nil {
		return err
	}
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	if _, _, code := syscall.Syscall6(calls.rename, f.Fd(), uintptr(unsafe.Pointer(a)), f.Fd(), uintptr(unsafe.Pointer(b)), flag, 0); code != 0 {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: code}
	}
	return nil
}

func removeAt(dir *os.Root, name string, flag uintptr) error {
	a, err := single(name)
	if err != nil {
		return err
	}
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	if _, _, code := syscall.Syscall6(calls.unlink, f.Fd(), uintptr(unsafe.Pointer(a)), flag, 0, 0, 0); code != 0 {
		return &os.PathError{Op: "remove", Path: name, Err: code}
	}
	return nil
}

// single 只接受目录下的一个名字，多段路径会经由中间的软链走到别处。
func single(name string) (*byte, error) {
	if !canSwap {
		return nil, errors.ErrUnsupported
	}
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrInvalid}
	}
	return syscall.BytePtrFromString(name)
}
