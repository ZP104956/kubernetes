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
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestNewFsnotifyWatcherInitAndAddWatch(t *testing.T) {
	dir, err := ioutil.TempDir("", "watcher-test-")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(dir)

	w := NewFsnotifyWatcher()
	if err := w.Init(nil, nil); err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if err := w.AddWatch(dir); err != nil {
		t.Fatalf("AddWatch(%q) returned error: %v", dir, err)
	}
	if err := w.AddWatch(filepath.Join(dir, "does-not-exist")); err == nil {
		t.Errorf("AddWatch of nonexistent path expected error, got nil")
	}
}

func TestFsnotifyWatcherRunFiresEventHandler(t *testing.T) {
	dir, err := ioutil.TempDir("", "watcher-test-")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(dir)

	events := make(chan fsnotify.Event, 10)
	w := NewFsnotifyWatcher()
	if err := w.Init(func(event fsnotify.Event) {
		events <- event
	}, func(err error) {
		t.Errorf("unexpected error from watcher: %v", err)
	}); err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if err := w.AddWatch(dir); err != nil {
		t.Fatalf("AddWatch returned error: %v", err)
	}
	w.Run()

	// Trigger a filesystem event the watcher should observe.
	target := filepath.Join(dir, "created.txt")
	if err := ioutil.WriteFile(target, []byte("data"), 0644); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}

	deadline := time.After(10 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Name == target {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for fsnotify event for %q", target)
		}
	}
}

func TestFsnotifyWatcherRunCallsErrorHandler(t *testing.T) {
	// Run must not panic and must forward errors to the error handler when
	// they are delivered on the underlying watcher's error channel.
	errs := make(chan error, 1)
	w := &fsnotifyWatcher{}
	if err := w.Init(nil, func(err error) {
		errs <- err
	}); err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	w.Run()

	want := &os.PathError{Op: "watch", Path: "/tmp", Err: os.ErrPermission}
	w.watcher.Errors <- want

	select {
	case got := <-errs:
		if got != want {
			t.Errorf("error handler received %v, want %v", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for error handler to be called")
	}
}
