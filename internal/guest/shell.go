package guest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// begin is a line that every command writes first. The output before it comes from the files that the login shell reads,
// such as .bashrc.
var begin = "tweezers-" + rand.Text()

// shell returns a command that runs script in /bin/sh, with args as $0, $1 and so on. The SSH server passes it to the login shell
// of the account, which may be fish or tcsh. It is therefore a list of words that every shell reads alike: script and
// args have no line breaks, backslashes and single quotes. What varies comes through standard input.
func shell(script string, args ...string) string {
	s := "exec /bin/sh -c 'echo " + begin + "; echo " + begin + " >&2; " + script + "'"
	for _, a := range args {
		s += " '" + a + "'"
	}
	return s
}

const (
	findShell = `if command -v bash >/dev/null 2>&1; then echo bash; else echo sh; fi; id -u`

	// The script is read to its end before it runs, so that its programs do not read it.
	runScript = `eval "$(cat)"`
	// sudo does not read the password when it needs none. The shell then finds the password in front of the script
	// and would run it, so it skips everything up to a line that the password is not.
	runSudoScript = `while IFS= read -r l && [ "$l" != "$1" ]; do :; done; shift; unset l; ` + runScript

	sudoPassword = `sudo -S -k -p "" ` // reads the password from standard input and shows no prompt
	sudoNone     = `sudo -n `

	// kill -0 tells whether anything is left.
	stopGroup = `kill -s TERM -- "-$1"; sleep 1; kill -s KILL -- "-$1" 2>/dev/null; sleep 0.1; ! kill -0 -- "-$1" 2>/dev/null`
)

// ErrStillRunning is added to the error of a script that could not be stopped.
var ErrStillRunning = errors.New("the script could not be stopped and may still run in the guest")

var errLost = errors.New("the SSH connection ended before the result arrived; the guest may have stopped or restarted")

// afterBegin passes on what comes after the line begin.
type afterBegin struct {
	w    io.Writer
	b    []byte
	open bool
}

func (a *afterBegin) Write(p []byte) (int, error) {
	if a.open {
		return a.w.Write(p)
	}
	a.b = append(a.b, p...)
	if _, rest, ok := bytes.Cut(a.b, []byte(begin+"\n")); ok {
		a.open, a.b = true, nil
		if len(rest) > 0 {
			if _, err := a.w.Write(rest); err != nil {
				return 0, err
			}
		}
	} else if n := len(a.b) - len(begin); n > 0 {
		a.b = append([]byte{}, a.b[n:]...)
	}
	return len(p), nil
}

// output collects up to a limit of characters. The rest is read, so that the program goes on, and dropped.
type output struct {
	mu   sync.Mutex
	b    []byte
	more bool
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := min(len(p), utf8.UTFMax*(MaxOutput+100)-len(o.b)) // 100: the line with the process group
	o.b = append(o.b, p[:n]...)
	o.more = o.more || n < len(p)
	return len(p), nil
}

func (o *output) text() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return strings.ToValidUTF8(string(o.b), "\uFFFD")
}

// limit cuts s to what a result holds.
func limit(s string, more bool) (string, bool) {
	if utf8.RuneCountInString(s) > MaxOutput {
		s, more = string([]rune(s)[:MaxOutput]), true
	}
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), more
}

// process is a command that runs in the guest.
type process struct {
	client *ssh.Client
	opened chan *ssh.Session
	done   chan error
}

func start(client *ssh.Client, command string, in io.Reader, stdout, stderr io.Writer) process {
	p := process{client, make(chan *ssh.Session, 1), make(chan error, 1)}
	go func() {
		s, err := client.NewSession()
		if err != nil {
			p.done <- err
			return
		}
		defer s.Close()
		p.opened <- s
		s.Stdout, s.Stderr = &afterBegin{w: stdout}, &afterBegin{w: stderr}
		p.done <- run(s, command, in)
	}()
	return p
}

// run is Session.Run for commands that may end before they read all of their input, which is no error here.
func run(s *ssh.Session, command string, in io.Reader) error {
	w, err := s.StdinPipe()
	if err != nil {
		return err
	}
	if err := s.Start(command); err != nil {
		return err
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		if in != nil {
			io.Copy(w, in)
		}
		w.Close()
	}()
	err = s.Wait()
	s.Close() // ends the copy
	<-sent
	return err
}

// group returns the first line of the output. It may still be on its way when a script is stopped right after the start.
func (p process) group(stdout *output) string {
	for range 50 {
		if line, _, ok := strings.Cut(stdout.text(), "\n"); ok {
			return line
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ""
}

// end returns when nothing of the command goes on in this process.
func (p process) end() {
	select {
	case s := <-p.opened:
		s.Close()
	default:
	}
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		p.client.Close()
		<-p.done
	}
}

// runCommand runs a command to its end, or ends it when ctx is done.
func runCommand(ctx context.Context, client *ssh.Client, command string, in io.Reader, stdout, stderr io.Writer) error {
	p := start(client, command, in, stdout, stderr)
	select {
	case err := <-p.done:
		if !ended(err) && ctx.Err() != nil {
			return context.Cause(ctx)
		} else if !ended(err) {
			return errLost
		}
		return err
	case <-ctx.Done():
		p.end()
		return context.Cause(ctx)
	}
}

// ended reports whether a command ended by itself, also with an exit code other than 0.
func ended(err error) bool {
	var exit *ssh.ExitError
	return err == nil || errors.As(err, &exit)
}

// runShell runs a script in a Linux guest.
func (g *Guests) runShell(ctx context.Context, vm worker.VM, c cred.Credential, s Script) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	client, err := g.signIn(ctx, vm, c)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	var found output
	if err := runCommand(ctx, client, shell(findShell), nil, &found, io.Discard); !ended(err) {
		return nil, err
	}
	fields := strings.Fields(found.text())
	if len(fields) != 2 || fields[0] != "bash" && fields[0] != "sh" {
		return nil, errors.New("the stored account cannot run commands in this guest; check its login shell")
	}
	name, options := fields[0], ""
	if name == "bash" {
		options = " --norc" // bash reads .bashrc when it finds itself started through SSH
	}
	sudo := s.Sudo && fields[1] != "0"

	// A shell takes the line ends of Windows for a part of the command.
	in := strings.ReplaceAll(s.Text, "\r\n", "\n")
	// The first line is the process group of the script: the server starts each command in a session of its own.
	command := shell(`echo $$; exec `+name+options+` -c "$0"`, runScript)
	if sudo {
		as, password := asRoot(c)
		// A wrong password is found out alone: sudo would go on with the lines of the script as further tries.
		if err := runCommand(ctx, client, shell("exec "+as+"true"), strings.NewReader(password), io.Discard, io.Discard); !ended(err) {
			return nil, err
		} else if err != nil && password == "" {
			return nil, errors.New("sudo needs a password, and none is stored; the user can store the account again with its password")
		} else if err != nil {
			return nil, errors.New("sudo refused the stored account; check that it may use sudo and that the stored password is right")
		}
		mark := rand.Text()
		command = shell(`echo $$; exec `+as+name+options+` -c "$0" tweezers `+mark, runSudoScript)
		in = password + mark + "\n" + in
	}

	var stdout, stderr output
	p := start(client, command, strings.NewReader(in), &stdout, &stderr)
	select {
	case err = <-p.done:
	case <-ctx.Done():
		// Closing the connection would leave the script running.
		if g.stop(vm, c, p.group(&stdout), sudo) != nil {
			return nil, errors.Join(ctx.Err(), ErrStillRunning)
		}
		return nil, ctx.Err()
	}
	if !ended(err) {
		return nil, errLost
	}
	_, text, _ := strings.Cut(stdout.text(), "\n")
	problems := stderr.text()
	if sudo {
		problems = strings.TrimPrefix(problems, "\n") // sudo-rs ends the line of the prompt that it did not show
	}
	r := &Result{Shell: name}
	var cut bool
	r.Stdout, r.Truncated = limit(text, stdout.more)
	r.Stderr, cut = limit(problems, stderr.more)
	r.Truncated = r.Truncated || cut
	var exit *ssh.ExitError
	code := 0
	if errors.As(err, &exit) {
		code = exit.ExitStatus()
		r.Failed = exit.Signal() != ""
	}
	if !r.Failed {
		r.ExitCode = &code
	}
	return r, nil
}

// asRoot returns the start of a command that runs as root, and its standard input.
func asRoot(c cred.Credential) (command, in string) {
	if c.Password == "" {
		return sudoNone, ""
	}
	return sudoPassword, c.Password + "\n"
}

// stop ends the processes of a script through a connection of its own. The signals of the SSH protocol would not reach a
// script under sudo: the server sends them with the rights of the account.
func (g *Guests) stop(vm worker.VM, c cred.Credential, group string, sudo bool) error {
	if n, err := strconv.Atoi(group); err != nil || n < 2 {
		return errors.New("the process group of the script is not known")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := g.signIn(ctx, vm, c)
	if err != nil {
		return err
	}
	defer client.Close()
	as, in := "", ""
	if sudo {
		as, in = asRoot(c)
	}
	return runCommand(ctx, client, shell("exec "+as+`/bin/sh -c "$0" tweezers `+group, stopGroup), strings.NewReader(in), io.Discard, io.Discard)
}

// reason returns what a command wrote to standard error in one line.
func reason(stderr *output) string {
	s := []rune(strings.Join(strings.Fields(stderr.text()), " "))
	return string(s[:min(len(s), 500)])
}

func guestError(stderr *output) error {
	if r := reason(stderr); r != "" {
		return fmt.Errorf("the guest could not copy the file: %s", r)
	}
	return errors.New("the guest could not copy the file; check the path and the permissions of the account")
}
