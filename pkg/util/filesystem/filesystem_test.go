/*
Copyright 2020 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package filesystem

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// fsUnderTest bundles a Filesystem implementation with a writable root
// directory so that the same behavioral suite can run against every
// implementation of the Filesystem interface.
type fsUnderTest struct {
	name string
	fs   Filesystem
	root string
}

// implementations returns every Filesystem implementation together with a
// clean root directory to operate in. The DefaultFs entry uses a real
// temporary directory on the host, while the fake entry uses an in-memory
// filesystem.
func implementations(t *testing.T) []fsUnderTest {
	realRoot, err := ioutil.TempDir("", "fs-test-")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	t.Cleanup(func() {
		os.RemoveAll(realRoot)
	})

	fake := NewFakeFs()
	fakeRoot := "/fs-test"
	if err := fake.MkdirAll(fakeRoot, 0755); err != nil {
		t.Fatalf("failed to create fake root: %v", err)
	}

	return []fsUnderTest{
		{name: "DefaultFs", fs: DefaultFs{}, root: realRoot},
		{name: "FakeFs", fs: fake, root: fakeRoot},
	}
}

func TestCreateWriteReadFile(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			path := filepath.Join(impl.root, "hello.txt")
			f, err := impl.fs.Create(path)
			if err != nil {
				t.Fatalf("Create(%q) returned error: %v", path, err)
			}
			if got := f.Name(); got != path {
				t.Errorf("File.Name() = %q, want %q", got, path)
			}

			want := []byte("hello filesystem")
			n, err := f.Write(want)
			if err != nil {
				t.Fatalf("Write returned error: %v", err)
			}
			if n != len(want) {
				t.Errorf("Write wrote %d bytes, want %d", n, len(want))
			}
			if err := f.Sync(); err != nil {
				t.Errorf("Sync returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}

			got, err := impl.fs.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile(%q) returned error: %v", path, err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("ReadFile = %q, want %q", got, want)
			}
		})
	}
}

func TestStat(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			path := filepath.Join(impl.root, "stat.txt")
			f, err := impl.fs.Create(path)
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			content := []byte("0123456789")
			if _, err := f.Write(content); err != nil {
				t.Fatalf("Write returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}

			info, err := impl.fs.Stat(path)
			if err != nil {
				t.Fatalf("Stat(%q) returned error: %v", path, err)
			}
			if info.IsDir() {
				t.Errorf("Stat reported file as directory")
			}
			if info.Size() != int64(len(content)) {
				t.Errorf("Stat Size() = %d, want %d", info.Size(), len(content))
			}

			if _, err := impl.fs.Stat(filepath.Join(impl.root, "does-not-exist")); err == nil {
				t.Errorf("Stat of missing file expected error, got nil")
			}
		})
	}
}

func TestMkdirAllAndStatDir(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			dir := filepath.Join(impl.root, "a", "b", "c")
			if err := impl.fs.MkdirAll(dir, 0755); err != nil {
				t.Fatalf("MkdirAll(%q) returned error: %v", dir, err)
			}
			info, err := impl.fs.Stat(dir)
			if err != nil {
				t.Fatalf("Stat(%q) returned error: %v", dir, err)
			}
			if !info.IsDir() {
				t.Errorf("Stat did not report %q as a directory", dir)
			}
		})
	}
}

func TestRename(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			oldPath := filepath.Join(impl.root, "old.txt")
			newPath := filepath.Join(impl.root, "new.txt")
			want := []byte("rename me")

			f, err := impl.fs.Create(oldPath)
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			if _, err := f.Write(want); err != nil {
				t.Fatalf("Write returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}

			if err := impl.fs.Rename(oldPath, newPath); err != nil {
				t.Fatalf("Rename returned error: %v", err)
			}
			if _, err := impl.fs.Stat(oldPath); err == nil {
				t.Errorf("old path still exists after Rename")
			}
			got, err := impl.fs.ReadFile(newPath)
			if err != nil {
				t.Fatalf("ReadFile(%q) returned error: %v", newPath, err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("after Rename ReadFile = %q, want %q", got, want)
			}
		})
	}
}

func TestRemoveAndRemoveAll(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			// Remove a single file.
			file := filepath.Join(impl.root, "to-remove.txt")
			f, err := impl.fs.Create(file)
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}
			if err := impl.fs.Remove(file); err != nil {
				t.Fatalf("Remove returned error: %v", err)
			}
			if _, err := impl.fs.Stat(file); err == nil {
				t.Errorf("file still exists after Remove")
			}

			// RemoveAll a directory tree.
			dir := filepath.Join(impl.root, "tree")
			nested := filepath.Join(dir, "nested")
			if err := impl.fs.MkdirAll(nested, 0755); err != nil {
				t.Fatalf("MkdirAll returned error: %v", err)
			}
			nf, err := impl.fs.Create(filepath.Join(nested, "leaf.txt"))
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			if err := nf.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}
			if err := impl.fs.RemoveAll(dir); err != nil {
				t.Fatalf("RemoveAll returned error: %v", err)
			}
			if _, err := impl.fs.Stat(dir); err == nil {
				t.Errorf("directory still exists after RemoveAll")
			}
		})
	}
}

func TestTempDirAndTempFile(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			dir, err := impl.fs.TempDir(impl.root, "prefix-")
			if err != nil {
				t.Fatalf("TempDir returned error: %v", err)
			}
			info, err := impl.fs.Stat(dir)
			if err != nil {
				t.Fatalf("Stat(%q) returned error: %v", dir, err)
			}
			if !info.IsDir() {
				t.Errorf("TempDir result %q is not a directory", dir)
			}

			f, err := impl.fs.TempFile(dir, "tmp-")
			if err != nil {
				t.Fatalf("TempFile returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}
			if _, err := impl.fs.Stat(f.Name()); err != nil {
				t.Errorf("Stat of TempFile %q returned error: %v", f.Name(), err)
			}
		})
	}
}

func TestReadDir(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			dir := filepath.Join(impl.root, "readdir")
			if err := impl.fs.MkdirAll(dir, 0755); err != nil {
				t.Fatalf("MkdirAll returned error: %v", err)
			}
			names := []string{"a.txt", "b.txt", "c.txt"}
			for _, name := range names {
				f, err := impl.fs.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatalf("Create returned error: %v", err)
				}
				if err := f.Close(); err != nil {
					t.Fatalf("Close returned error: %v", err)
				}
			}

			entries, err := impl.fs.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir(%q) returned error: %v", dir, err)
			}
			var got []string
			for _, e := range entries {
				got = append(got, e.Name())
			}
			sort.Strings(got)
			if len(got) != len(names) {
				t.Fatalf("ReadDir returned %d entries %v, want %d %v", len(got), got, len(names), names)
			}
			for i := range names {
				if got[i] != names[i] {
					t.Errorf("ReadDir entry %d = %q, want %q", i, got[i], names[i])
				}
			}
		})
	}
}

func TestWalk(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			base := filepath.Join(impl.root, "walk")
			sub := filepath.Join(base, "sub")
			if err := impl.fs.MkdirAll(sub, 0755); err != nil {
				t.Fatalf("MkdirAll returned error: %v", err)
			}
			for _, p := range []string{filepath.Join(base, "top.txt"), filepath.Join(sub, "leaf.txt")} {
				f, err := impl.fs.Create(p)
				if err != nil {
					t.Fatalf("Create returned error: %v", err)
				}
				if err := f.Close(); err != nil {
					t.Fatalf("Close returned error: %v", err)
				}
			}

			visited := map[string]bool{}
			err := impl.fs.Walk(base, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				visited[path] = true
				return nil
			})
			if err != nil {
				t.Fatalf("Walk returned error: %v", err)
			}
			for _, want := range []string{base, sub, filepath.Join(base, "top.txt"), filepath.Join(sub, "leaf.txt")} {
				if !visited[want] {
					t.Errorf("Walk did not visit %q; visited=%v", want, visited)
				}
			}
		})
	}
}

func TestChtimes(t *testing.T) {
	for _, impl := range implementations(t) {
		t.Run(impl.name, func(t *testing.T) {
			path := filepath.Join(impl.root, "times.txt")
			f, err := impl.fs.Create(path)
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("Close returned error: %v", err)
			}

			mtime := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
			if err := impl.fs.Chtimes(path, mtime, mtime); err != nil {
				t.Fatalf("Chtimes returned error: %v", err)
			}
			info, err := impl.fs.Stat(path)
			if err != nil {
				t.Fatalf("Stat returned error: %v", err)
			}
			if !info.ModTime().Equal(mtime) {
				t.Errorf("ModTime = %v, want %v", info.ModTime(), mtime)
			}
		})
	}
}
