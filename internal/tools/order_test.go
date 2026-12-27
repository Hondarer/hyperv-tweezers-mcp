package tools

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// ordered is a worker that takes some time for everything and serves in the order of arrival. The time of list
// decides whether another input can come between an input and its screen.
type ordered struct {
	turn chan struct{}
	ops  []string
}

func (o *ordered) Call(ctx context.Context, r worker.Request) (*worker.Response, error) {
	o.turn <- struct{}{}
	defer func() { <-o.turn }()
	time.Sleep(2 * time.Millisecond)
	if r.Op != "list" {
		o.ops = append(o.ops, r.Op)
	}
	return (&fake{}).Call(ctx, r)
}

func TestInputAndScreenStayTogether(t *testing.T) {
	o := &ordered{turn: make(chan struct{}, 1)}
	cs := connect(t, Deps{Worker: o, Policy: everything})
	for i := range 100 {
		o.ops = nil
		var wg sync.WaitGroup
		wg.Go(func() { call(t, cs, "vm_mouse", map[string]any{"vm": "lab", "x": 0, "y": 0, "action": "click"}) })
		wg.Go(func() { call(t, cs, "vm_key", map[string]any{"vm": "lab", "key": "enter"}) })
		wg.Wait()
		if got := strings.Join(o.ops, " "); got != "mouse screen keys screen" && got != "keys screen mouse screen" {
			t.Fatalf("run %d: %s", i, got)
		}
	}
}

// late answers a canceled input at once, as worker.Client does, while the input goes on until the test ends it.
type late struct {
	fake
	end chan struct{}
}

func (l *late) Call(ctx context.Context, r worker.Request) (*worker.Response, error) {
	if r.Ended == nil {
		return l.fake.Call(ctx, r)
	}
	go func() { <-l.end; r.Ended() }()
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCanceledInputKeepsItsTurn(t *testing.T) {
	l := &late{end: make(chan struct{})}
	d := manageDeps(&manager{}, everything)
	d.Worker = l
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := d.key(ctx, nil, keyIn{VM: "lab", Key: "enter"}); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("canceled: %v after %s", err, time.Since(start))
	}
	soon, stop := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer stop()
	if unlock, err := vmlock.Lock(soon, vmlock.Input, labID); err == nil {
		unlock()
		t.Error("the turn was free while the input went on")
	}
	close(l.end)
	unlock, err := vmlock.Lock(t.Context(), vmlock.Input, labID)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}

func TestCanceledInputIsNotSent(t *testing.T) {
	unlock, err := vmlock.Lock(t.Context(), vmlock.Input, labID)
	if err != nil {
		t.Fatal(err)
	}
	l, records := logged(t)
	f := &fake{}
	d := manageDeps(&manager{}, everything)
	d.Worker, d.Audit = f, l
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	_, _, err = d.key(ctx, nil, keyIn{VM: "lab", Key: "enter"})
	// Looking at the screen does not wait for the input of others.
	if res, text := call(t, connect(t, d), "vm_screenshot", map[string]any{"vm": "lab"}); res.IsError {
		t.Errorf("vm_screenshot: %s", text)
	}
	unlock()
	if err == nil || len(f.inputs()) != 0 {
		t.Errorf("%v; sent %+v", err, f.inputs())
	}
	if got := records(); len(got) != 3 || got[0].Error != "" || got[1].Error == "" || got[1].Tool != "vm_key" {
		t.Errorf("records: %+v", got)
	}
}
