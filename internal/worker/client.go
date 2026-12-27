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

	"github.com/hondarer/hyperv-tweezers-mcp/internal/job"
)

// callTimeout ends a worker that stopped answering, for example in a WMI call that never returns.
// The time that the request itself may wait is added to it.
const callTimeout = 60 * time.Second

// ErrStart means the worker could not be started or did not pass the protocol check.
var ErrStart = errors.New("start the worker")

// ErrProtocol identifies a failed version check without inspecting worker error text.
var ErrProtocol = errors.New("the protocol versions differ; use tweezers and tweezers-worker from the same release")

// Client starts the worker on the first call and again after it ended.
type Client struct {
	path    string
	args    []string // tests only
	timeout time.Duration
	turn    chan struct{} // holds one value while a request is with the worker

	mu     sync.Mutex
	proc   *process
	closed bool
}

// NewClient returns a client for the worker executable at path.
func NewClient(path string) *Client {
	return &Client{path: path, timeout: callTimeout, turn: make(chan struct{}, 1)}
}

// Call sends req and waits for its response. The worker runs one operation at a time, so a request is sent only
// after the one before it was answered. Its time limit starts then: a request that waited in the worker would
// reach its limit during the operation of another call, and stopping the worker would end that one too.
//
// A canceled call leaves the worker running: an input that has been sent completes, so that no key stays pressed.
func (c *Client) Call(ctx context.Context, req Request) (*Response, error) {
	ended := req.Ended
	if ended == nil {
		ended = func() {}
	}
	select {
	case c.turn <- struct{}{}:
	case <-ctx.Done():
		ended()
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil { // both cases above can be ready
		<-c.turn
		ended()
		return nil, err
	}
	type result struct {
		res *Response
		err error
	}
	done := make(chan result, 1)
	go func() {
		// This goes on after ctx was canceled. Without it nobody would stop a worker that hangs in the canceled
		// operation, and the calls after it would wait forever.
		defer func() { <-c.turn; ended() }()
		res, err := c.send(req)
		done <- result{res, err}
	}()
	select {
	case r := <-done:
		return r.res, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) send(req Request) (*Response, error) {
	p, err := c.process()
	if err != nil {
		return nil, err
	}
	if req.Watch != nil {
		req.Watch(-1)
	}
	return p.call(req, c.timeout+time.Duration(req.TimeoutMs)*time.Millisecond)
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
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	res, err := p.call(Request{Op: "hello"}, c.timeout)
	if err == nil && (res.Hello == nil || res.Hello.Protocol != ProtocolVersion) {
		err = ErrProtocol
	}
	if err != nil {
		p.kill()
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	c.proc = p
	return p, nil
}

// pending is a request that waits for its response.
type pending struct {
	answer chan *Response
	watch  func(percent int)
}

// process is one run of the worker.
type process struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	job   *job.Job

	mu      sync.Mutex
	nextID  int64
	pending map[int64]pending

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
	j, err := job.Start(cmd)
	if err != nil {
		return nil, err
	}
	p := &process{cmd: cmd, stdin: stdin, job: j, pending: map[int64]pending{}, done: make(chan struct{})}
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
		waiting := p.pending[res.ID]
		if res.Progress == nil {
			delete(p.pending, res.ID)
		}
		p.mu.Unlock()
		switch {
		case res.Progress == nil && waiting.answer != nil:
			waiting.answer <- &res
		case res.Progress != nil && waiting.watch != nil:
			waiting.watch(*res.Progress)
		}
	}
	p.kill()
	p.cmd.Wait()
	p.job.Close()
	close(p.done)
}

// call must not run twice at the same time.
func (p *process) call(req Request, timeout time.Duration) (*Response, error) {
	ch := make(chan *Response, 1)
	p.mu.Lock()
	p.nextID++
	req.ID = p.nextID
	p.pending[req.ID] = pending{ch, req.Watch}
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
	if _, err := p.stdin.Write(append(line, '\n')); err != nil {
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
	case <-timer.C:
		forget()
		p.kill()
		<-p.done // or the next call would still use this process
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
