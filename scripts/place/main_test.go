package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const runEnv = "TWEEZERS_TEST_PLACE"

// The test binary stands in for an executable that runs.
func TestMain(m *testing.M) {
	if os.Getenv(runEnv) != "" {
		fmt.Println("running")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func content(t *testing.T, dir string) map[string]string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name()] = string(data)
	}
	return got
}

const front, back = "tweezers.exe", "tweezers-worker.exe"

func TestPlace(t *testing.T) {
	staging := folder(t, map[string]string{front: "new front", back: "new back"})
	for name, tt := range map[string]struct {
		before map[string]string
		names  []string
		after  map[string]string
	}{
		"both":      {map[string]string{front: "1", back: "2"}, executables, map[string]string{front: "new front", back: "new back"}},
		"first":     {nil, executables, map[string]string{front: "new front", back: "new back"}},
		"one":       {map[string]string{front: "1", back: "2"}, []string{back}, map[string]string{front: "1", back: "new back"}},
		"left over": {map[string]string{front: "1", front + ".new": "x", back + ".old": "x"}, executables, map[string]string{front: "new front", back: "new back"}},
	} {
		t.Run(name, func(t *testing.T) {
			dist := folder(t, tt.before)
			if err := place(staging, dist, tt.names); err != nil {
				t.Fatal(err)
			}
			if got := content(t, dist); !maps.Equal(got, tt.after) {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestUnused(t *testing.T) {
	for _, dist := range []string{folder(t, map[string]string{front: "1", back: "2"}), folder(t, nil), filepath.Join(t.TempDir(), "missing")} {
		if err := unused(dist); err != nil {
			t.Error(err)
		}
	}
}

func TestInUse(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	staging := folder(t, map[string]string{front: "new front", back: "new back"})
	for _, used := range executables {
		t.Run(used, func(t *testing.T) {
			before := map[string]string{front: "1", back: "2"}
			before[used] = string(self)
			dist := folder(t, before)
			cmd := exec.Command(filepath.Join(dist, used))
			cmd.Env = append(os.Environ(), runEnv+"=1")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { stdin.Close(); cmd.Wait() }()
			if line, _ := bufio.NewReader(stdout).ReadString('\n'); line != "running\n" {
				t.Fatalf("the program: %q", line)
			}
			in := regexp.MustCompile(regexp.QuoteMeta(used) + ` is in use by PID (\d+) \(started (\d{4}-\d\d-\d\d \d\d:\d\d:\d\d)\)\. `)
			err = unused(dist)
			if err == nil {
				t.Fatal("unused: no error")
			}
			if m := in.FindStringSubmatch(err.Error()); m == nil || m[1] != strconv.Itoa(cmd.Process.Pid) {
				t.Errorf("unused: %v, want PID %d", err, cmd.Process.Pid)
			} else if at, err := time.ParseInLocation(time.DateTime, m[2], time.Local); err != nil || time.Since(at).Abs() > time.Minute {
				t.Errorf("started %s: %v", m[2], err)
			}
			for _, names := range [][]string{executables, {front}, {back}} {
				if err := place(staging, dist, names); err == nil || !strings.Contains(err.Error(), used+" is in use") {
					t.Errorf("%v: err = %v", names, err)
				}
				if got := content(t, dist); !maps.Equal(got, before) {
					t.Errorf("%v: the files changed", names)
				}
			}
		})
	}
}

// Whichever step fails, the files are those of before.
func TestUndo(t *testing.T) {
	defer func() { rename = os.Rename }()
	staging := folder(t, map[string]string{front: "new front", back: "new back"})
	before := map[string]string{front: "1", back: "2"}
	for step := range 4 {
		dist := folder(t, before)
		n := 0
		rename = func(from, to string) error {
			n++
			if n > step {
				return errors.New("no")
			}
			return os.Rename(from, to)
		}
		if err := place(staging, dist, executables); err == nil {
			t.Errorf("step %d: no error", step)
		}
		if got := content(t, dist); !maps.Equal(got, before) {
			t.Errorf("step %d: %v", step, got)
		}
	}
	if err := place(folder(t, map[string]string{front: "new front"}), folder(t, before), executables); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that was not built: %v", err)
	}
}
