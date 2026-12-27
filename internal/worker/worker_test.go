package worker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test binary stands in for the worker when it is started with a mode as its argument.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "fake-worker" {
		fakeWorker(os.Args[2])
		return
	}
	os.Exit(m.Run())
}

func fakeWorker(mode string) {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var req Request
		json.Unmarshal(in.Bytes(), &req)
		res := Response{ID: req.ID}
		switch req.Op {
		case "hello":
			res.Hello = &Hello{Protocol: ProtocolVersion}
			if mode == "old" {
				res.Hello.Protocol++
			}
		case "fail":
			res.Error = "no such thing"
		case "slow":
			time.Sleep(300 * time.Millisecond)
		case "hang":
			time.Sleep(time.Hour) // Go ends a program in which nothing can run any more, so select {} is no hang
		case "crash":
			os.Exit(3)
		case "steps":
			for _, percent := range []int{0, 50, 100} {
				line, _ := json.Marshal(Response{ID: req.ID, Progress: &percent})
				fmt.Println(string(line))
			}
			res.Typed = "done"
		case "pid":
			res.VMs = []VM{{ID: fmt.Sprint(os.Getpid()), Name: req.VM}}
		}
		line, _ := json.Marshal(res)
		fmt.Println(string(line))
	}
}

func newFake(t *testing.T, mode string) *Client {
	c := NewClient(os.Args[0])
	c.args = []string{"fake-worker", mode}
	t.Cleanup(c.Close)
	return c
}

func pid(t *testing.T, c *Client) string {
	t.Helper()
	res, err := c.Call(context.Background(), Request{Op: "pid"})
	if err != nil {
		t.Fatal(err)
	}
	return res.VMs[0].ID
}

func TestCall(t *testing.T) {
	c := newFake(t, "")
	first := pid(t, c)
	if _, err := c.Call(context.Background(), Request{Op: "fail"}); err == nil || err.Error() != "no such thing" {
		t.Errorf("fail: %v", err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			name := fmt.Sprint("vm", i)
			res, err := c.Call(context.Background(), Request{Op: "pid", VM: name})
			if err != nil || res.VMs[0].Name != name {
				t.Errorf("%s: %+v, %v", name, res, err)
			}
		})
	}
	wg.Wait()
	if again := pid(t, c); again != first {
		t.Errorf("the worker restarted: %s, %s", first, again)
	}
}

// Lines about the progress reach the request that they belong to, and are not its response.
func TestProgress(t *testing.T) {
	c := newFake(t, "")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			var mu sync.Mutex
			var got []int
			res, err := c.Call(context.Background(), Request{Op: "steps", Watch: func(percent int) {
				mu.Lock()
				defer mu.Unlock()
				got = append(got, percent)
			}})
			mu.Lock()
			defer mu.Unlock()
			if err != nil || res.Typed != "done" || !slices.Equal(got, []int{-1, 0, 50, 100}) {
				t.Errorf("%+v, %v; progress %v", res, err, got)
			}
		})
		wg.Go(func() {
			if res, err := c.Call(context.Background(), Request{Op: "steps"}); err != nil || res.Typed != "done" {
				t.Errorf("without Watch: %+v, %v", res, err)
			}
		})
	}
	wg.Wait()
}

func TestCancelKeepsWorker(t *testing.T) {
	c := newFake(t, "")
	first := pid(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Call(ctx, Request{Op: "slow"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("slow: %v", err)
	}
	if again := pid(t, c); again != first {
		t.Error("the worker restarted after a canceled call")
	}
}

// Each call has the full time limit for itself, however long it waited for others.
func TestOneAtATime(t *testing.T) {
	c := newFake(t, "")
	first := pid(t, c)
	c.timeout = 500 * time.Millisecond // slow takes 300
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := c.Call(context.Background(), Request{Op: "slow"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if again := pid(t, c); again != first {
		t.Error("the worker restarted")
	}
}

func TestCancelWhileWaiting(t *testing.T) {
	c := newFake(t, "")
	first := pid(t, c)
	var wg sync.WaitGroup
	wg.Go(func() { c.Call(context.Background(), Request{Op: "slow"}) })
	for len(c.turn) == 0 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Call(ctx, Request{Op: "crash"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("crash: %v", err)
	}
	wg.Wait()
	if again := pid(t, c); again != first {
		t.Error("the canceled request was sent")
	}
}

// A worker that hangs in a canceled operation is stopped at the time limit, and the next call gets a new one.
func TestCancelHang(t *testing.T) {
	c := newFake(t, "")
	first := pid(t, c)
	c.timeout = 500 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.Call(ctx, Request{Op: "hang"}); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 400*time.Millisecond {
		t.Errorf("hang: %v after %s", err, time.Since(start))
	}
	next, cancelNext := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelNext()
	c.turn <- struct{}{} // the watch ended
	c.timeout = callTimeout
	<-c.turn
	res, err := c.Call(next, Request{Op: "pid"})
	if err != nil || res.VMs[0].ID == first {
		t.Errorf("after the hang: %+v, %v", res, err)
	}
}

// Ended comes once for every request, and for a canceled one only when the worker is done with it.
func TestEnded(t *testing.T) {
	count := func(req Request) (Request, chan time.Time) {
		ended := make(chan time.Time, 2)
		req.Ended = func() { ended <- time.Now() }
		return req, ended
	}
	once := func(name string, ended chan time.Time) time.Time {
		t.Helper()
		var at time.Time
		select {
		case at = <-ended:
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: Ended was not called", name)
		}
		select {
		case <-ended:
			t.Errorf("%s: Ended was called twice", name)
		case <-time.After(20 * time.Millisecond):
		}
		return at
	}
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	c := newFake(t, "")
	pid(t, c)
	for _, op := range []string{"pid", "fail", "crash"} {
		req, ended := count(Request{Op: op})
		c.Call(t.Context(), req)
		once(op, ended)
	}
	pid(t, c)

	slow, slowEnded := count(Request{Op: "slow"}) // takes 300 ms
	start := time.Now()
	if _, err := c.Call(short(), slow); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 250*time.Millisecond {
		t.Errorf("canceled: %v after %s", err, time.Since(start))
	}
	waiting, waitingEnded := count(Request{Op: "crash"})
	c.Call(short(), waiting)
	never := once("canceled while it waited", waitingEnded)
	if at := once("canceled", slowEnded); at.Sub(start) < 290*time.Millisecond || never.After(at) {
		t.Errorf("canceled: ended after %s, the request that waited after %s", at.Sub(start), never.Sub(start))
	}

	c.turn <- struct{}{}
	c.timeout = 200 * time.Millisecond
	<-c.turn
	hang, hangEnded := count(Request{Op: "hang"})
	c.Call(short(), hang)
	once("hang", hangEnded)

	missing, missingEnded := count(Request{Op: "pid"})
	if _, err := NewClient(os.Args[0]+".missing").Call(t.Context(), missing); !errors.Is(err, ErrStart) {
		t.Errorf("no worker: %v", err)
	}
	once("no worker", missingEnded)
}

func TestRestart(t *testing.T) {
	for _, op := range []string{"crash", "hang"} {
		t.Run(op, func(t *testing.T) {
			c := newFake(t, "")
			first := pid(t, c)
			c.timeout = 500 * time.Millisecond
			want := map[string]string{"crash": "ended before it answered", "hang": "did not answer in 500ms"}[op]
			if _, err := c.Call(context.Background(), Request{Op: op}); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("err = %v, want %q", err, want)
			}
			c.mu.Lock()
			p := c.proc
			c.mu.Unlock()
			<-p.done
			c.timeout = callTimeout
			if again := pid(t, c); again == first {
				t.Error("the worker did not restart")
			}
		})
	}
}

func TestVersionMismatch(t *testing.T) {
	c := newFake(t, "old")
	if _, err := c.Call(context.Background(), Request{Op: "pid"}); err == nil || !strings.Contains(err.Error(), "same release") {
		t.Errorf("err = %v", err)
	}
}

func TestClose(t *testing.T) {
	c := newFake(t, "")
	pid(t, c)
	c.Close()
	if !c.proc.ended() {
		t.Error("the worker is still running")
	}
	if _, err := c.Call(context.Background(), Request{Op: "pid"}); err == nil {
		t.Error("a call after Close succeeded")
	}
}

func TestPNG(t *testing.T) {
	// red, green, blue, white in RGB565 little endian
	s := Screen{Width: 2, Height: 2, RGB565: []byte{0x00, 0xF8, 0xE0, 0x07, 0x1F, 0x00, 0xFF, 0xFF}}
	data, err := s.PNG()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for i, w := range want {
		if got := color.RGBAModel.Convert(img.At(i%2, i/2)); got != w {
			t.Errorf("pixel %d = %v, want %v", i, got, w)
		}
	}
	s.Width = 3
	if _, err := s.PNG(); err == nil {
		t.Error("a screen of the wrong size was accepted")
	}
}
