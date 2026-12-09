package system

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestMergeFolder checks each entry kind: moved, identical, different and
// skipped, and that src stays while a conflict remains.
func TestMergeFolder(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "old"), filepath.Join(t.TempDir(), "new")
	writeFile(t, filepath.Join(src, "onlyold", "a.yml"), "old")
	writeFile(t, filepath.Join(src, "same", "a.yml"), "same")
	writeFile(t, filepath.Join(dst, "same", "a.yml"), "same")
	writeFile(t, filepath.Join(src, "differs", "a.yml"), "old")
	writeFile(t, filepath.Join(dst, "differs", "a.yml"), "new")
	writeFile(t, filepath.Join(src, ".TEMPLATE", "a.yml"), "old")
	writeFile(t, filepath.Join(dst, ".TEMPLATE", "a.yml"), "new")

	res, err := MergeFolder(context.Background(), src, dst, ".TEMPLATE")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Moved, []string{"onlyold"}) || !slices.Equal(res.Removed, []string{"same"}) ||
		!slices.Equal(res.Conflicts, []string{"differs"}) || len(res.Failed) != 0 {
		t.Fatalf("got %+v", res)
	}
	if got := readFile(t, filepath.Join(dst, "onlyold", "a.yml")); got != "old" {
		t.Errorf("moved entry: got %q", got)
	}
	if exists(filepath.Join(src, "same")) {
		t.Error("identical entry left in src")
	}
	if got := readFile(t, filepath.Join(dst, "differs", "a.yml")); got != "new" {
		t.Errorf("conflict overwrote dst: got %q", got)
	}
	if got := readFile(t, filepath.Join(src, "differs", "a.yml")); got != "old" {
		t.Errorf("conflict lost src: got %q", got)
	}
	if got := readFile(t, filepath.Join(dst, ".TEMPLATE", "a.yml")); got != "new" {
		t.Errorf("skipped entry touched dst: got %q", got)
	}
	if !exists(filepath.Join(src, ".TEMPLATE")) {
		t.Error("skipped entry removed while a conflict remains")
	}
}

// TestMergeFolderRemovesSrc checks src goes once only skipped entries remain,
// and that dst is created when missing.
func TestMergeFolderRemovesSrc(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "old"), filepath.Join(t.TempDir(), "user", "apps")
	writeFile(t, filepath.Join(src, "app", "a.yml"), "x")
	writeFile(t, filepath.Join(src, ".TEMPLATE", "a.yml"), "x")

	res, err := MergeFolder(context.Background(), src, dst, ".TEMPLATE")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Moved, []string{"app"}) {
		t.Fatalf("got %+v", res)
	}
	if exists(src) {
		t.Error("src not removed")
	}
	if exists(filepath.Join(dst, ".TEMPLATE")) {
		t.Error("skipped entry moved")
	}
}

// TestSameTree checks content, extra files and nesting all count.
func TestSameTree(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(a, "x", "y.yml"), "1")
	writeFile(t, filepath.Join(b, "x", "y.yml"), "1")
	if !sameTree(a, b) {
		t.Error("identical trees reported different")
	}
	writeFile(t, filepath.Join(b, "x", "z.yml"), "1")
	if sameTree(a, b) {
		t.Error("extra file not noticed")
	}
	writeFile(t, filepath.Join(a, "x", "z.yml"), "2")
	if sameTree(a, b) {
		t.Error("different content not noticed")
	}
}
