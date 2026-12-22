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
			select {}
		case "crash":
			os.Exit(3)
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

func TestRestart(t *testing.T) {
	for _, op := range []string{"crash", "hang"} {
		t.Run(op, func(t *testing.T) {
			c := newFake(t, "")
			first := pid(t, c)
			c.timeout = 500 * time.Millisecond
			if _, err := c.Call(context.Background(), Request{Op: op}); err == nil {
				t.Fatal("no error")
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
