package guest

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/job"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
)

//go:embed copy.ps1
var copyScript string

const chunk = (1 << 20) - 1 // a multiple of three, so a full Base64 line needs no padding

type Transfer struct {
	Folder, Relative, GuestPath string
	To, Overwrite               bool
	Limit                       int64
}

type Copied struct {
	Bytes  int64
	SHA256 string
}

func header(c cred.Credential, t *Transfer, temp string) string {
	in := map[string]any{"vm": c.VMID, "user": c.User, "password": c.Password, "ready": t == nil}
	if t != nil {
		in["path"], in["temp"], in["to"], in["overwrite"], in["chunk"] = t.GuestPath, temp, t.To, t.Overwrite, chunk
	}
	b, _ := json.Marshal(in)
	return base64.StdEncoding.EncodeToString(b) + "\n"
}

// Ready opens a session without running a guest command.
func Ready(ctx context.Context, c cred.Credential) (bool, error) {
	unlock, err := vmlock.Lock(ctx, vmlock.Exec, c.VMID)
	if err != nil {
		return false, err
	}
	defer unlock()
	return probe(ctx, c, strings.TrimPrefix(copyScript, "\ufeff"))
}

func probe(ctx context.Context, c cred.Credential, script string) (bool, error) {
	out, err := runPowerShell(ctx, script, header(c, nil, ""))
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(string(out)) {
	case "ready":
		return false, nil
	case "retry":
		return true, errors.New("PowerShell Direct is not ready yet")
	}
	return false, errors.New("PowerShell Direct could not sign in. A guest that shuts down or restarts refuses the account too: wait for restarted or heartbeat first. Otherwise check the stored account; repeated tries can lock it")
}

func Copy(ctx context.Context, c cred.Credential, t Transfer, watch func(int)) (Copied, error) {
	unlock, err := vmlock.Lock(ctx, vmlock.Exec, c.VMID)
	if err != nil {
		return Copied{}, err
	}
	defer unlock()
	watch(0)
	return t.copy(ctx, c, watch, strings.TrimPrefix(copyScript, "\ufeff"), 60*time.Second)
}

var (
	tooLarge = errors.New("the file exceeds --copy-limit")
	exists   = errors.New("the destination exists; specify overwrite=true to replace it")
	mismatch = errors.New("the file size or SHA-256 did not match; check the source and try again")
	failed   = errors.New("PowerShell Direct could not copy the file; check the guest path, permissions and connection")
)

// refused returns the error for a reply that is not the expected one. The script puts the reason after its first word.
func refused(reply string) error {
	word, encoded, _ := strings.Cut(reply, " ")
	reason, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(reason) == 0 || word != "connect" && word != "failed" {
		return failed
	}
	if word == "connect" {
		return fmt.Errorf("PowerShell Direct could not connect; check the stored account and the guest: %s", strings.TrimSpace(string(reason)))
	}
	return fmt.Errorf("the guest could not copy the file: %s", strings.TrimSpace(string(reason)))
}

func (t Transfer) copy(ctx context.Context, c cred.Credential, watch func(int), script string, idle time.Duration) (Copied, error) {
	return t.withHostFile(ctx, func(f *os.File, size int64, temp string) (Copied, error) {
		if t.To {
			temp = filepath.Join(filepath.Dir(t.GuestPath), temp)
		}
		return t.stream(ctx, c, script, f, size, watch, idle, temp)
	})
}

// withHostFile opens the file on the host and calls stream to copy it. For a copy from the guest, the file gets its name
// when stream has succeeded. temp is a name for a temporary file.
func (t Transfer) withHostFile(ctx context.Context, stream func(f *os.File, size int64, temp string) (Copied, error)) (result Copied, err error) {
	root, err := os.OpenRoot(t.Folder)
	if err != nil {
		return result, err
	}
	defer root.Close()
	dir, err := root.OpenRoot(filepath.Dir(t.Relative))
	if err != nil {
		return result, err
	}
	defer dir.Close()
	name := filepath.Base(t.Relative)
	temp := ".tweezers-" + rand.Text() + ".tmp"
	var f *os.File
	var size int64
	if t.To {
		f, err = dir.Open(name)
		if err != nil {
			return result, err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return result, err
		}
		if !info.Mode().IsRegular() {
			return result, errors.New("choose a single regular file on the host")
		}
		size = info.Size()
		if size > t.Limit {
			return result, tooLarge
		}
	} else {
		if info, e := dir.Lstat(name); e == nil {
			if !info.Mode().IsRegular() {
				return result, errors.New("choose a regular destination file on the host")
			}
			if !t.Overwrite {
				return result, exists
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return result, e
		}
		// Never expose incomplete or unverified data under the destination name.
		f, err = dir.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return result, err
		}
		defer func() {
			f.Close()
			if temp != "" {
				if e := dir.Remove(temp); e != nil {
					err = errors.Join(err, e)
				}
			}
		}()
	}
	result, err = stream(f, size, temp)
	if err != nil || t.To {
		return result, err
	}
	if err = f.Close(); err != nil {
		return result, err
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if t.Overwrite {
		err = dir.Rename(temp, name)
		if err == nil {
			temp = ""
		}
	} else {
		// Root.Rename replaces a file that appeared during the copy. Link fails atomically instead.
		err = dir.Link(temp, name)
		if errors.Is(err, os.ErrExist) {
			err = exists
		} else if err != nil {
			err = fmt.Errorf("could not name the file; on a file system without hard links, specify overwrite=true: %w", err)
		}
	}
	return result, err
}

func (t Transfer) stream(ctx context.Context, c cred.Credential, script string, f *os.File, size int64, watch func(int), idle time.Duration, temp string) (Copied, error) {
	cmd, err := powerShell(script)
	if err != nil {
		return Copied{}, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return Copied{}, err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Copied{}, err
	}
	defer out.Close()
	j, err := job.Start(cmd)
	if err != nil {
		return Copied{}, err
	}
	defer j.Close()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timer := time.AfterFunc(idle, func() { cancel(fmt.Errorf("no copy progress for %s; check the connection", idle)) })
	defer timer.Stop()
	// EOF lets PowerShell remove the guest temporary file even on cancellation.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-done:
			return
		case <-ctx.Done():
		}
		go in.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second): // a chunk may still be on its way
			cmd.Process.Kill()
		}
	}()
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 2*chunk)
	request := func(line string) string {
		if _, err := io.WriteString(in, line); err != nil || !scan.Scan() {
			return ""
		}
		return scan.Text()
	}
	start := request(header(c, &t, temp))
	result, err := t.exchange(ctx, f, size, start, request, func(percent int) {
		timer.Reset(idle)
		watch(percent)
	})
	in.Close()
	closed := strings.HasPrefix(start, "connect")
	for scan.Scan() {
		closed = scan.Text() == "closed"
	}
	if wait := cmd.Wait(); err == nil && (!closed || wait != nil) {
		err = failed
	}
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	if t.To && !closed {
		err = fmt.Errorf("%w; a temporary file may remain in the guest: %s", err, temp)
	}
	return result, err
}

// Each request has one reply, so neither side queues the rest of the file.
func (t Transfer) exchange(ctx context.Context, f *os.File, size int64, start string, request func(string) string, progress func(int)) (result Copied, err error) {
	switch {
	case start == "exists":
		return result, exists
	case t.To && start == "send":
	case !t.To && strings.HasPrefix(start, "size "):
		size, err = strconv.ParseInt(start[5:], 10, 64)
		if err != nil || size < 0 {
			return result, failed
		}
		if size > t.Limit {
			return result, tooLarge
		}
	default:
		return result, refused(start)
	}
	progress(0)
	hash := sha256.New()
	buf := make([]byte, chunk)
	for {
		if ctx.Err() != nil {
			return result, context.Cause(ctx)
		}
		var n int
		var end string
		if t.To {
			n, err = f.Read(buf)
			if err != nil && err != io.EOF {
				return result, err
			}
		} else {
			line := request("next\n")
			if strings.HasPrefix(line, "end ") {
				end = line[4:]
			} else if strings.HasPrefix(line, "failed") {
				return result, refused(line)
			} else {
				if len(line) > base64.StdEncoding.EncodedLen(chunk) {
					return result, failed
				}
				n, err = base64.StdEncoding.Decode(buf, []byte(line))
				if err != nil || n == 0 || n > chunk {
					return result, failed
				}
			}
		}
		if n == 0 {
			result.SHA256 = fmt.Sprintf("%x", hash.Sum(nil))
			if size != result.Bytes || (!t.To && !strings.EqualFold(end, result.SHA256)) {
				return result, mismatch
			}
			if ctx.Err() != nil {
				return result, context.Cause(ctx)
			}
			if t.To {
				switch reply := request("end " + result.SHA256 + "\n"); reply {
				case "done":
				case "mismatch":
					return result, mismatch
				default:
					return result, refused(reply)
				}
			}
			return result, nil
		}
		if int64(n) > t.Limit-result.Bytes {
			return result, tooLarge
		}
		result.Bytes += int64(n)
		if result.Bytes > size {
			return result, mismatch
		}
		hash.Write(buf[:n])
		if t.To {
			if reply := request(base64.StdEncoding.EncodeToString(buf[:n]) + "\n"); reply != "next" {
				return result, refused(reply)
			}
		} else if _, err = f.Write(buf[:n]); err != nil {
			return result, err
		}
		progress(int(float64(result.Bytes) * 100 / float64(size)))
	}
}
