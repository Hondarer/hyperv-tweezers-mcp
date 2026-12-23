// Package session keeps the tools of tweezers running for agents that cannot register an MCP server. The user
// starts a session in a terminal and decides there what it may do. The commands of package cli connect to it once
// per command.
//
// A session listens on a Unix domain socket in a folder that only the current user can use. The first line that a
// client sends selects the protocol: a control request ({"tweezers_session":"status"} or "stop") gets one line of
// JSON back, and anything else starts an MCP session.
package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
)

const (
	// EnvName selects the session of a command without --session.
	EnvName = "TWEEZERS_SESSION"
	// EnvDir sets the folder of the session files.
	EnvDir = "TWEEZERS_SESSION_DIR"

	controlKey  = "tweezers_session"
	stopTimeout = 10 * time.Second
)

// State describes a session. session status and session list print it.
type State struct {
	Name     string    `json:"name"`
	PID      int       `json:"pid"`
	Started  time.Time `json:"started"`
	Version  string    `json:"version"`
	Elevated bool      `json:"elevated"`
	// AllowedVMs holds the names and IDs as the user gave them.
	AllowedVMs []string            `json:"allowed_vms"`
	Permitted  []policy.Permission `json:"permitted"`
	AuditLog   string              `json:"audit_log,omitempty"`
}

// ErrNotRunning reports that no session of the name accepts connections.
var ErrNotRunning = errors.New("no such session is running; the user can start one in a terminal with: tweezers session start")

type server struct {
	state State
	mcp   *mcp.Server
	stop  context.CancelFunc
	conns sync.WaitGroup
}

// Serve runs a session until ctx ends or a client stops it. It calls ready when clients can connect.
func Serve(ctx context.Context, state State, tools *mcp.Server, ready func()) error {
	if err := checkName(state.Name); err != nil {
		return err
	}
	dir, err := folder()
	if err != nil {
		return err
	}
	sock := filepath.Join(dir, state.Name+socketSuffix)
	if len(sock) > maxSocketPath {
		return fmt.Errorf("the path of the socket has more than %d bytes; set %s to a folder with a shorter path", maxSocketPath, EnvDir)
	}
	if err := ensureFolder(dir); err != nil {
		return fmt.Errorf("the folder of the sessions: %w", err)
	}
	held, err := lock(dir, state.Name)
	if errors.Is(err, errLocked) {
		return fmt.Errorf("session %q is running already; stop it with: tweezers session stop --session %s", state.Name, state.Name)
	}
	if err != nil {
		return err
	}
	defer held.Close()

	removeStaleImages(dir)
	if err := removeImages(dir, state.Name); err != nil {
		return fmt.Errorf("delete the images of the previous session: %w", err)
	}
	if err := os.Mkdir(filepath.Join(dir, state.Name+imagesSuffix), 0o700); err != nil {
		return err
	}
	defer func() { _ = removeImages(dir, state.Name) }()

	// A session that ended abruptly leaves its socket.
	if err := os.Remove(sock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", sock, err)
	}
	defer ln.Close() // deletes the socket too

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &server{state: state, mcp: tools, stop: cancel}
	context.AfterFunc(ctx, func() { ln.Close() })
	ready()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() == nil {
				return fmt.Errorf("accept a connection: %w", err)
			}
			break
		}
		s.conns.Go(func() { s.handle(ctx, conn) })
	}
	done := make(chan struct{})
	go func() { s.conns.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second): // Windows gives a closed console 5 seconds
	}
	return nil
}

func (s *server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	in := bufio.NewReader(conn)
	first, err := in.ReadBytes('\n')
	if err != nil {
		return
	}
	var req map[string]any
	if json.Unmarshal(first, &req) == nil && req[controlKey] != nil {
		switch req[controlKey] {
		case "status":
			_ = json.NewEncoder(conn).Encode(s.state)
		case "stop":
			_, _ = io.WriteString(conn, "{}\n")
			s.stop()
		}
		return
	}
	ss, err := s.mcp.Connect(ctx, &mcp.IOTransport{Reader: reader{io.MultiReader(bytes.NewReader(first), in), conn}, Writer: conn}, nil)
	if err == nil {
		_ = ss.Wait()
	}
}

type reader struct {
	io.Reader
	io.Closer
}

// Dial connects to the session.
func Dial(name string) (net.Conn, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	dir, err := folder()
	if err != nil {
		return nil, err
	}
	// Whoever owns the folder gets what the client sends.
	if err := checkFolder(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotRunning
	} else if err != nil {
		return nil, fmt.Errorf("the folder of the sessions: %w", err)
	}
	conn, err := net.DialTimeout("unix", filepath.Join(dir, name+socketSuffix), 5*time.Second)
	if err != nil {
		return nil, ErrNotRunning
	}
	return conn, nil
}

func control(name, request string, answer any) error {
	conn, err := Dial(name)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(conn).Encode(map[string]string{controlKey: request}); err != nil {
		return ErrNotRunning
	}
	if err := json.NewDecoder(conn).Decode(answer); err != nil {
		return ErrNotRunning
	}
	return nil
}

// Status returns the state of a running session.
func Status(name string) (State, error) {
	var s State
	err := control(name, "status", &s)
	return s, err
}

// List returns the states of the running sessions, sorted by name.
func List() ([]State, error) {
	dir, err := folder()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir) // sorted
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var list []State
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), socketSuffix); ok {
			if s, err := Status(name); err == nil {
				list = append(list, s)
			}
		}
	}
	return list, nil
}

// Stop ends a session and waits until it has deleted its files.
func Stop(name string) error {
	if err := control(name, "stop", &struct{}{}); err != nil {
		return err
	}
	dir, err := folder()
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(stopTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if l, err := lock(dir, name); err == nil {
			return l.Close()
		}
	}
	return fmt.Errorf("the session did not end within %s", stopTimeout)
}
