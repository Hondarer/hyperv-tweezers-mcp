// Package audit records tool calls as JSON Lines.
package audit

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Record is one tool call. It never holds typed text, which may be a password.
type Record struct {
	Time   string `json:"time"`
	Tool   string `json:"tool"`
	VM     string `json:"vm,omitempty"`
	VMID   string `json:"vm_id,omitempty"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
}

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
