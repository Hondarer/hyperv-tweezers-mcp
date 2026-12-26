// Package audit records tool calls as JSON Lines.
package audit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Record is one line about a tool call. It never holds typed text, which may be a password.
type Record struct {
	Time   string `json:"time"`
	Call   string `json:"call"` // the same in all lines of a call
	Tool   string `json:"tool"`
	VM     string `json:"vm,omitempty"`
	VMID   string `json:"vm_id,omitempty"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
}

var (
	process = func() string {
		b := make([]byte, 4)
		rand.Read(b) // never fails
		return hex.EncodeToString(b)
	}()
	calls atomic.Int64
)

// NewCall returns the value of Record.Call for the next call. Several processes may write to the same file, so a
// counter alone would not do.
func NewCall() string { return fmt.Sprintf("%s-%d", process, calls.Add(1)) }

// Logger appends records to a file. A nil Logger discards them.
type Logger struct {
	mu sync.Mutex
	f  *os.File
}

// Open opens path for appending.
func Open(path string) (*Logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{f: f}, nil
}

// Path returns the configured file name, or an empty string when logging is off.
func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.f.Name()
}

// Write adds r with the current time.
func (l *Logger) Write(r Record) error {
	if l == nil {
		return nil
	}
	r.Time = time.Now().Format(time.RFC3339Nano)
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.f.Write(append(line, '\n'))
	return err
}

// Close closes the file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	return l.f.Close()
}
