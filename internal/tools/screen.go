package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

var errPaused = errors.New("the VM is paused; use vm_power with resume first")

func (d Deps) capture(ctx context.Context, vm worker.VM, in screenshotIn, out *screenOut) ([]byte, error) {
	if vm.State == "paused" {
		return nil, errPaused
	}
	if in.X != nil || in.Y != nil || in.Width != 0 || in.Height != 0 {
		if in.X == nil || in.Y == nil || in.Width == 0 || in.Height == 0 {
			return nil, errors.New("give x, y, width and height together")
		}
		out.Region = &worker.Region{X: *in.X, Y: *in.Y, Width: in.Width, Height: in.Height}
	}
	if in.ChangedSince != "" {
		changed, err := poll(ctx, cmp.Or(in.Timeout, 10), cmp.Or(d.PollInterval, 200*time.Millisecond), func(ctx context.Context) (bool, error) {
			res, err := d.Worker.Call(ctx, worker.Request{Op: "screen_changed", VM: vm.ID, Since: in.ChangedSince, Region: out.Region})
			if err != nil {
				return false, fmt.Errorf("cannot compare screens: %w; get a new image with vm_screenshot", err)
			}
			if res.Changed == nil {
				return false, errors.New("the worker could not compare the screens; get a new image with vm_screenshot")
			}
			return *res.Changed, nil
		})
		if err != nil {
			return nil, err
		}
		out.Changed = &changed
		in.Wait = true
	} else if in.Timeout != 0 {
		return nil, errors.New("give timeout_seconds only with changed_since")
	}
	return d.screen(ctx, vm, in.Wait, out)
}

func cropScreen(s *worker.Screen, r *worker.Region) (*worker.Screen, error) {
	if r.X < 0 || r.Y < 0 || r.Width < 1 || r.Height < 1 || r.Width > s.Width || r.Height > s.Height || r.X > s.Width-r.Width || r.Y > s.Height-r.Height {
		return nil, errors.New("choose a region inside the screen; vm_screenshot without a region returns its size")
	}
	if s.Width > len(s.RGB565)/2/s.Height || s.Width*s.Height*2 != len(s.RGB565) {
		return nil, errors.New("the worker returned an incomplete screen")
	}
	out := &worker.Screen{Width: r.Width, Height: r.Height, RGB565: make([]byte, 0, r.Width*r.Height*2)}
	for y := r.Y; y < r.Y+r.Height; y++ {
		start := (y*s.Width + r.X) * 2
		out.RGB565 = append(out.RGB565, s.RGB565[start:start+r.Width*2]...)
	}
	return out, nil
}
