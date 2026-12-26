package vmlock

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const lockEnv = "TWEEZERS_TEST_LOCK"

// TestMain lets this program hold the lock of a VM as another process.
func TestMain(m *testing.M) {
	if id := os.Getenv(lockEnv); id != "" {
		if _, err := Lock(context.Background(), Input, id); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("locked")
		time.Sleep(time.Minute) // until it is killed
	}
	os.Exit(m.Run())
}

func TestLock(t *testing.T) {
	const id = "00000000-0000-0000-0000-00000000AAAA"
	var running, most atomic.Int32
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			unlock, err := Lock(t.Context(), Input, id)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			if n := running.Add(1); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(20 * time.Millisecond)
			running.Add(-1)
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("%d calls ran at the same time", most.Load())
	}

	other := exec.Command(os.Args[0])
	other.Env = append(os.Environ(), lockEnv+"="+strings.ToLower(id))
	out, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer other.Process.Kill()
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
		t.Fatalf("the other process: %q", line)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := Lock(ctx, Input, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v while another process holds the lock", err)
	}
	if unlock, err := Lock(t.Context(), Input, "other-vm"); err != nil {
		t.Errorf("another VM: %v", err)
	} else {
		unlock()
	}
	if unlock, err := Lock(t.Context(), Exec, id); err != nil {
		t.Errorf("another use: %v", err)
	} else {
		unlock()
	}
	other.Process.Kill()
	other.Wait()
	ctx, cancel = context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	unlock, err := Lock(ctx, Input, id)
	if err != nil {
		t.Fatalf("after the other process was killed: %v", err)
	}
	unlock()
}
