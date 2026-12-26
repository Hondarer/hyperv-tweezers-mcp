package guest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const copyIdle = 60 * time.Second

// Each script reads what it needs from the first lines: the path, and then the temporary file and the mode, or the size.
// They need only the basic commands of a Linux system.
const (
	readNames = `IFS= read -r p; IFS= read -r t; IFS= read -r o; if [ -d "$p" ]; then echo folder; exit; fi; `
	// set -C refuses to open a file that exists.
	upload = readNames + `if [ "$o" = keep ] && { [ -e "$p" ] || [ -L "$p" ]; }; then echo exists; exit; fi; set -C; exec 3>"$t"; cat >&3 && echo done`
	// ln refuses to replace a file that appeared during the copy; mv would do it.
	rename = readNames + `if [ "$o" = replace ]; then mv -f "$t" "$p" && echo done; exit; fi; if ln "$t" "$p"; then rm -f "$t"; echo done; elif [ -e "$p" ]; then echo exists; fi`
	// The upload may be about to create the file when it is stopped at once.
	remove   = `IFS= read -r t; rm -f "$t"; sleep 0.2; rm -f "$t"`
	size     = `IFS= read -r p; if [ -d "$p" ]; then echo folder; elif [ -e "$p" ] && [ ! -f "$p" ]; then echo special; else wc -c <"$p"; fi`
	download = `IFS= read -r p; IFS= read -r n; exec head -c "$n" <"$p"`
	sum      = `IFS= read -r p; IFS= read -r n; head -c "$n" <"$p" | sha256sum`
)

// shellCopy is one transfer with a Linux guest.
type shellCopy struct {
	Transfer
	client *ssh.Client
	alive  func() // starts the time without progress anew
	watch  func(int)
	size   int64
}

// copyShell copies a file over SSH. The content goes through standard input and output.
func (g *Guests) copyShell(ctx context.Context, vm worker.VM, c cred.Credential, t Transfer, watch func(int), idle time.Duration) (Copied, error) {
	return t.withHostFile(ctx, func(f *os.File, size int64, temp string) (Copied, error) {
		client, err := g.signIn(ctx, vm, c)
		if err != nil {
			return Copied{}, err
		}
		defer client.Close()
		ctx, cancel := context.WithCancelCause(ctx)
		defer cancel(nil)
		timer := time.AfterFunc(idle, func() { cancel(fmt.Errorf("no copy progress for %s; check the connection", idle)) })
		defer timer.Stop()
		s := shellCopy{t, client, func() { timer.Reset(idle) }, watch, size}
		if t.To {
			return s.upload(ctx, f, path.Join(path.Dir(t.GuestPath), temp))
		}
		return s.download(ctx, f)
	})
}

// ask runs one of the scripts and returns the last line of its output.
func (s *shellCopy) ask(ctx context.Context, script string, in io.Reader) (string, error) {
	var stdout, stderr output
	err := runCommand(ctx, s.client, shell(script), in, &stdout, &stderr)
	word := strings.TrimSpace(stdout.text())
	switch {
	case !ended(err):
		return "", err
	case word == "exists":
		return "", exists
	case word == "folder":
		return "", errFolder
	case word == "special":
		return "", errors.New("guest_path is no regular file")
	case err != nil || word == "":
		return "", guestError(&stderr)
	}
	return word, nil
}

var errFolder = errors.New("guest_path is a folder; name a file")

// sum returns the SHA-256 of the first n bytes of a file in the guest. That shows no progress, so the answers of the
// server count instead.
func (s *shellCopy) sum(ctx context.Context, file string, n int64) (string, error) {
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Second):
			}
			if _, _, err := s.client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				return
			}
			s.alive()
		}
	}()
	out, err := s.ask(ctx, sum, strings.NewReader(fmt.Sprintf("%s\n%d\n", file, n)))
	hash, _, _ := strings.Cut(out, " ")
	return hash, err
}

// content passes the content of the host file on and watches the limit.
type content struct {
	s    *shellCopy
	f    *os.File
	n    int64
	hash hash.Hash
	err  error // why the copy must end
}

func (c *content) add(p []byte) error {
	if int64(len(p)) > c.s.Limit-c.n {
		c.err = tooLarge
		return c.err
	}
	if len(p) == 0 {
		return nil
	}
	c.n += int64(len(p))
	c.hash.Write(p)
	c.s.alive()
	c.s.watch(int(min(100, float64(c.n)*100/float64(max(c.s.size, 1)))))
	return nil
}

func (c *content) Read(p []byte) (int, error) {
	n, err := c.f.Read(p)
	if err != nil && err != io.EOF {
		c.err = err
	}
	if e := c.add(p[:n]); e != nil {
		return 0, e
	}
	return n, err
}

func (c *content) Write(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	if err := c.add(p); err != nil {
		return 0, err
	}
	n, err := c.f.Write(p)
	c.err = err
	return n, err
}

func (c *content) copied() Copied { return Copied{c.n, fmt.Sprintf("%x", c.hash.Sum(nil))} }

func (s *shellCopy) upload(ctx context.Context, f *os.File, temp string) (_ Copied, err error) {
	mode := "keep"
	if s.Overwrite {
		mode = "replace"
	}
	names := s.GuestPath + "\n" + temp + "\n" + mode + "\n"
	c := &content{s: s, f: f, hash: sha256.New()}
	word, err := s.ask(ctx, upload, io.MultiReader(strings.NewReader(names), c))
	if c.err == nil && (errors.Is(err, exists) || errors.Is(err, errFolder)) {
		return Copied{}, err // nothing was written
	}
	defer func() {
		if err == nil {
			return
		}
		// ctx may be done already.
		clean, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if runCommand(clean, s.client, shell(remove), strings.NewReader(temp+"\n"), io.Discard, io.Discard) != nil {
			err = fmt.Errorf("%w; a temporary file may remain in the guest: %s", err, temp)
		}
	}()
	switch {
	case ctx.Err() != nil:
		return Copied{}, context.Cause(ctx)
	case c.err != nil:
		return Copied{}, c.err
	case err != nil:
		return Copied{}, err
	case word != "done" || c.n != s.size:
		return Copied{}, mismatch
	}
	result := c.copied()
	hash, err := s.sum(ctx, temp, c.n)
	if err != nil {
		return Copied{}, err
	}
	if hash != result.SHA256 {
		return Copied{}, mismatch
	}
	if _, err = s.ask(ctx, rename, strings.NewReader(names)); err != nil {
		return Copied{}, err
	}
	return result, nil
}

// download copies what the file holds at the start, so that a log can grow meanwhile.
func (s *shellCopy) download(ctx context.Context, f *os.File) (Copied, error) {
	word, err := s.ask(ctx, size, strings.NewReader(s.GuestPath+"\n"))
	if err != nil {
		return Copied{}, err
	}
	if s.size, err = strconv.ParseInt(word, 10, 64); err != nil {
		return Copied{}, errors.New("the guest did not tell the size of the file")
	}
	if s.size > s.Limit {
		return Copied{}, tooLarge
	}
	c := &content{s: s, f: f, hash: sha256.New()}
	var stderr output
	err = runCommand(ctx, s.client, shell(download), strings.NewReader(fmt.Sprintf("%s\n%d\n", s.GuestPath, s.size)), c, &stderr)
	switch {
	case ctx.Err() != nil:
		return Copied{}, context.Cause(ctx)
	case c.err != nil:
		return Copied{}, c.err
	case err != nil && !ended(err):
		return Copied{}, err
	case err != nil:
		return Copied{}, guestError(&stderr)
	}
	hash, err := s.sum(ctx, s.GuestPath, s.size)
	if err != nil {
		return Copied{}, err
	}
	result := c.copied()
	if result.Bytes != s.size || hash != result.SHA256 {
		return Copied{}, mismatch
	}
	return result, nil
}
