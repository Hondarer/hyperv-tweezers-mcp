package session

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
)

// useFolder gives the test a session folder of its own that does not exist yet.
func useFolder(t *testing.T) string {
	t.Helper()
	base, err := os.MkdirTemp("", "tw") // t.TempDir is too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	dir := filepath.Join(base, "s")
	t.Setenv(EnvDir, dir)
	return dir
}

type waitIn struct{}

// start runs a session with the tool "wait", which runs until it is canceled. The returned function ends the
// session and returns its error.
func start(t *testing.T, name string, canceled chan<- struct{}) func() error {
	t.Helper()
	tools := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	mcp.AddTool(tools, &mcp.Tool{Name: "wait"}, func(ctx context.Context, _ *mcp.CallToolRequest, _ waitIn) (*mcp.CallToolResult, any, error) {
		canceled <- struct{}{} // started
		<-ctx.Done()
		canceled <- struct{}{}
		return nil, nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	ready, ended := make(chan struct{}), make(chan error, 1)
	state := State{Name: name, PID: 1, AllowedVMs: []string{"lab"}, Permitted: policy.Policy{AllowInput: true}.Permitted()}
	go func() { ended <- Serve(ctx, state, tools, func() { close(ready) }) }()
	stop := func() error {
		cancel()
		select {
		case err := <-ended:
			ended <- err
			return err
		case <-time.After(5 * time.Second):
			return errors.New("the session did not end")
		}
	}
	t.Cleanup(func() { _ = stop() })
	select {
	case <-ready:
	case err := <-ended:
		t.Fatal(err)
	}
	return stop
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestSession(t *testing.T) {
	dir := useFolder(t)
	if _, err := Status("a"); !errors.Is(err, ErrNotRunning) {
		t.Errorf("status before the start: %v", err)
	}
	if list, err := List(); err != nil || len(list) != 0 || exists(dir) {
		t.Errorf("list before the start: %v, %v", list, err)
	}
	stopA := start(t, "a", nil)
	start(t, "b", nil)
	if s, err := Status("a"); err != nil || s.Name != "a" || !slices.Equal(s.AllowedVMs, []string{"lab"}) || !s.Permitted.Input || s.Permitted.Exec || s.Permitted.Power == nil {
		t.Errorf("status: %+v, %v", s, err)
	}
	if list, err := List(); err != nil || len(list) != 2 || list[0].Name != "a" || list[1].Name != "b" {
		t.Errorf("list: %+v, %v", list, err)
	}
	if err := Serve(t.Context(), State{Name: "A"}, nil, nil); err == nil || !strings.Contains(err.Error(), "running already") {
		t.Errorf("second start: %v", err)
	}
	if err := Stop("b"); err != nil {
		t.Error(err)
	}
	if err := stopA(); err != nil {
		t.Error(err)
	}
	for _, name := range []string{"a", "b"} {
		if err := Stop(name); !errors.Is(err, ErrNotRunning) {
			t.Errorf("stop after the end: %v", err)
		}
		if exists(filepath.Join(dir, name+socketSuffix)) || exists(filepath.Join(dir, name+imagesSuffix)) {
			t.Errorf("session %s left files", name)
		}
	}
	start(t, "a", nil) // the lock and the folder that stay do not prevent a new start
}

func TestEndCancelsCalls(t *testing.T) {
	useFolder(t)
	canceled := make(chan struct{})
	stop := start(t, "a", canceled)
	expect := func(what string) {
		t.Helper()
		select {
		case <-canceled:
		case <-time.After(5 * time.Second):
			t.Fatal("not in time: " + what)
		}
	}
	call := func() net.Conn {
		conn, err := Dial("a")
		if err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
		if err != nil {
			t.Fatal(err)
		}
		go func() { _, _ = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "wait"}) }()
		expect("the call starts")
		return conn
	}
	call().Close() // the client was killed; ClientSession.Close would wait for the call
	expect("the call ends with its client")
	call()
	go func() { _ = stop() }()
	expect("the call ends with the session")
}

func TestImages(t *testing.T) {
	dir := useFolder(t)
	if _, err := SaveImage("a", []byte("x")); err == nil {
		t.Error("an image was saved without a session")
	}
	stop := start(t, "a", nil)
	var paths []string
	for range 2 {
		path, err := SaveImage("a", []byte("x"))
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, filepath.Base(path))
	}
	if !slices.Equal(paths, []string{"0001.png", "0002.png"}) {
		t.Errorf("paths: %v", paths)
	}
	// Images that a session left when it was killed go with the next start of any session. Those of a running
	// session stay, and so do folders with other files.
	for _, path := range []string{"old.images/0001.png", "mine.images/0001.png", "mine.images/keep.txt"} {
		path = filepath.Join(dir, path)
		_ = os.Mkdir(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stopB := start(t, "b", nil)
	if exists(filepath.Join(dir, "old.images")) || !exists(filepath.Join(dir, "a.images", "0002.png")) || !exists(filepath.Join(dir, "mine.images", "keep.txt")) {
		t.Error("the wrong images were deleted")
	}
	_, _ = stop(), stopB()
	if exists(filepath.Join(dir, "a.images")) {
		t.Error("the images are still there after the session")
	}
}

// An elevated session must not delete files elsewhere when the user puts a junction in its place.
func TestImagesFollowNoLink(t *testing.T) {
	dir := useFolder(t)
	stop := start(t, "a", nil)
	outside := t.TempDir()
	kept := filepath.Join(outside, "0001.png")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	junction := func(path string) {
		t.Helper()
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", path, outside).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, out)
		}
	}
	junction(filepath.Join(dir, "a.images", "0001.png"))
	junction(filepath.Join(dir, "old.images"))
	removeStaleImages(dir)
	_ = stop()
	if !exists(kept) {
		t.Fatal("a file outside the folder was deleted")
	}
	if err := os.Remove(filepath.Join(dir, "a.images")); err == nil {
		t.Error("the folder was empty but not deleted")
	}
	_ = os.RemoveAll(filepath.Join(dir, "a.images"))
	junction(filepath.Join(dir, "a.images"))
	if err := Serve(t.Context(), State{Name: "a"}, nil, nil); err == nil {
		t.Error("a session started with a link as its folder of images")
	}
	if !exists(kept) {
		t.Fatal("a file outside the folder was deleted")
	}
}

func TestFolder(t *testing.T) {
	dir := useFolder(t)
	if err := ensureFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := ensureFolder(dir); err != nil {
		t.Errorf("a folder made by tweezers is refused: %v", err)
	}
	if out, err := exec.Command("icacls", dir, "/grant", "*S-1-5-32-545:(OI)(CI)R").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	if err := ensureFolder(dir); err == nil || !strings.Contains(err.Error(), "other users can use") {
		t.Errorf("a folder that other users can read is accepted: %v", err)
	}
	if _, err := Dial("a"); err == nil || errors.Is(err, ErrNotRunning) {
		t.Errorf("a client uses the folder: %v", err)
	}
	link := dir + "l"
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, t.TempDir()).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	if err := ensureFolder(link); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a link is accepted: %v", err)
	}
	t.Setenv(EnvDir, filepath.Join(dir, strings.Repeat("x", maxSocketPath)))
	if err := Serve(t.Context(), State{Name: "a"}, nil, nil); err == nil || !strings.Contains(err.Error(), EnvDir) {
		t.Errorf("a path that is too long: %v", err)
	}
}

func TestLongestSocketPath(t *testing.T) {
	dir := useFolder(t)
	t.Setenv(EnvDir, dir+strings.Repeat("x", maxSocketPath-len(dir)-len(`\a.sock`)))
	start(t, "a", nil)
	if _, err := Status("a"); err != nil {
		t.Error(err)
	}
}

func TestNames(t *testing.T) {
	for _, name := range []string{"default", "a", "web-1.x_2", strings.Repeat("a", 32)} {
		if err := checkName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "a b", `a\b`, "a/b", "NUL", "con", strings.Repeat("a", 33), "あ"} {
		if checkName(name) == nil {
			t.Errorf("%q is accepted", name)
		}
	}
	t.Setenv(EnvName, "env")
	if Name("") != "env" || Name("option") != "option" {
		t.Error("the order of the names is wrong")
	}
	t.Setenv(EnvName, "")
	if Name("") != "default" {
		t.Error("the default name is wrong")
	}
}
