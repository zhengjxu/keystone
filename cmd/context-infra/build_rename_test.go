//go:build darwin || linux

package main

import (
	"maps"
	"os"
	"testing"
)

// 删除只认直接父目录下的一个名字：目录与文件各删各的，不跟随软链，不删非空目录。
func TestRemoveTouchesOnlyOneName(t *testing.T) {
	box := t.TempDir()
	put(t, box+"/file", "x")
	put(t, box+"/full/file", "x")
	mkdir(t, box+"/empty")
	mkdir(t, box+"/out/empty")
	link(t, "out", box+"/dirlink")
	link(t, "file", box+"/filelink")
	root, err := os.OpenRoot(box)
	do(t, err)
	defer root.Close()
	before := fingerprint(t, box)
	for _, name := range []string{"", ".", "..", "/", "out/empty", "out/empty/", "empty/", "dirlink/empty", "full/file", "file\x00", "none"} {
		if removeDir(root, name) == nil || removeFile(root, name) == nil {
			t.Errorf("%q 应当拒绝", name)
		}
	}
	for _, name := range []string{"file", "full", "dirlink", "filelink"} {
		if removeDir(root, name) == nil {
			t.Errorf("removeDir 不该删掉 %s", name)
		}
	}
	for _, name := range []string{"full", "empty"} {
		if removeFile(root, name) == nil {
			t.Errorf("removeFile 不该删掉目录 %s", name)
		}
	}
	if after := fingerprint(t, box); !maps.Equal(before, after) {
		t.Fatalf("不该改动任何东西\n前 %v\n后 %v", before, after)
	}
	do(t, removeDir(root, "empty"))
	do(t, removeFile(root, "file"))
	do(t, removeFile(root, "dirlink")) // 只删软链本身
	delete(before, "empty")
	delete(before, "file")
	delete(before, "dirlink")
	if after := fingerprint(t, box); !maps.Equal(before, after) {
		t.Errorf("删得不对\n应为 %v\n实际 %v", before, after)
	}
}
