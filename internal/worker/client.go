package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// callTimeout ends a worker that stopped answering, for example in a WMI call that never returns.
// It must exceed the longest wait that a screen request may ask for.
const callTimeout = 60 * time.Second

// Client starts the worker on the first call and again after it ended.
type Client struct {
	path    string
	args    []string // tests only
	timeout time.Duration

	mu     sync.Mutex
	proc   *process
	closed bool
}

// NewClient returns a client for the worker executable at path.
func NewClient(path string) *Client {
	return &Client{path: path, timeout: callTimeout}
}

// Call sends req and waits for its response. A canceled call leaves the worker running: an input that has
// been sent completes, so that no key stays pressed.
func (c *Client) Call(ctx context.Context, req Request) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := c.process()
	if err != nil {
		return nil, err
	}
	return p.call(ctx, req, c.timeout)
}

// Close ends the worker. Later calls fail.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.proc != nil {
		c.proc.stop()
	}
}

func (c *Client) process() (*process, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errors.New("the worker is closed")
	}
	if c.proc != nil && !c.proc.ended() {
		return c.proc, nil
	}
	p, err := start(c.path, c.args)
	if err != nil {
		return nil, fmt.Errorf("start the worker: %w", err)
	}
	res, err := p.call(context.Background(), Request{Op: "hello"}, c.timeout)
	if err == nil && (res.Hello == nil || res.Hello.Protocol != ProtocolVersion) {
		err = errors.New("the protocol versions differ; use tweezers and tweezers-worker from the same release")
	}
	if err != nil {
		p.kill()
		return nil, fmt.Errorf("start the worker: %w", err)
	}
	c.proc = p
	return p, nil
}

// process is one run of the worker.
type process struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	job   windows.Handle

	writeMu sync.Mutex // keeps request lines whole

	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan *Response

	done chan struct{} // closed when the output ended
}

func start(path string, args []string) (*process, error) {
	cmd := exec.Command(path, args...)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	job, err := newJob()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	p := &process{cmd: cmd, stdin: stdin, job: job, pending: map[int64]chan *Response{}, done: make(chan struct{})}
	// The job ends the worker when tweezers is killed. The worker starts no processes, so the gap between
	// Start and the assignment does not matter; there the end of standard input ends it.
	if err := assign(job, cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		return nil, err
	}
	go p.read(stdout)
	return p, nil
}

func (p *process) read(stdout io.Reader) {
	r := bufio.NewReaderSize(stdout, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			break
		}
		var res Response
		if json.Unmarshal(line, &res) != nil {
			break // not the worker's protocol; nothing after this can be trusted
		}
		p.mu.Lock()
		ch := p.pending[res.ID]
		delete(p.pending, res.ID)
		p.mu.Unlock()
		if ch != nil {
			ch <- &res
		}
	}
	p.kill()
	p.cmd.Wait()
	windows.CloseHandle(p.job)
	close(p.done)
}

func (p *process) call(ctx context.Context, req Request, timeout time.Duration) (*Response, error) {
	ch := make(chan *Response, 1)
	p.mu.Lock()
	p.nextID++
	req.ID = p.nextID
	p.pending[req.ID] = ch
	p.mu.Unlock()
	forget := func() {
		p.mu.Lock()
		delete(p.pending, req.ID)
		p.mu.Unlock()
	}

	line, err := json.Marshal(req)
	if err != nil {
		forget()
		return nil, err
	}
	p.writeMu.Lock()
	_, err = p.stdin.Write(append(line, '\n'))
	p.writeMu.Unlock()
	if err != nil {
		forget()
		return nil, errors.New("the worker ended")
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-ch:
		if res.Error != "" {
			return nil, errors.New(res.Error)
		}
		return res, nil
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	case <-timer.C:
		forget()
		p.kill()
		return nil, fmt.Errorf("the worker did not answer in %s and was stopped", timeout)
	case <-p.done:
		return nil, errors.New("the worker ended before it answered; the operation may have taken effect")
	}
}

func (p *process) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) kill() { p.cmd.Process.Kill() }

// stop lets the current operation finish, then ends the worker.
func (p *process) stop() {
	p.stdin.Close()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		p.kill()
		<-p.done
	}
}

func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func assign(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(job, h)
}
