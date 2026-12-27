package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const (
	answerWithin  = 50 * time.Second // agents commonly give up after 60
	keepResults   = 10 * time.Minute
	maxResults    = 20 // finished operations whose results are kept
	maxUnfinished = 20 // operations that go on after their call was answered
	progressSteps = 10 // notifications while a call waits as long as it may
)

// An operation may take longer than an agent waits for an answer.
type operation struct {
	id     string // the same as audit.Record.Call
	vm     string // its name; rec holds what the agent passed, which may be the ID
	rec    audit.Record
	start  time.Time
	cancel context.CancelCauseFunc
	done   chan struct{}

	// The mutex of operations guards the rest.
	begun   bool // it is no longer waiting for its turn
	percent *int // reported by Hyper-V or calculated from bytes copied
	kept    bool // its number was returned
	ended   time.Time
	out     operationResult
	err     error
}

// operations holds the ones whose number was returned. The results stay in memory: the output of a script may hold
// a password, and an elevated session must not write files.
type operations struct {
	mu   sync.Mutex
	kept map[string]*operation
	keep time.Duration
}

func newOperations() *operations {
	return &operations{kept: map[string]*operation{}, keep: keepResults}
}

// operationOut is the part of the result that all operations share. Some agents pass only the JSON to the model, so
// that it also holds what the text says.
type operationOut struct {
	State     string `json:"state" jsonschema:"done, running, or waiting (for its turn; it has not started)"`
	Operation string `json:"operation,omitempty" jsonschema:"number for vm_operation_status and vm_operation_cancel, when the operation goes on"`
	Elapsed   *int   `json:"elapsed_seconds,omitempty" jsonschema:"seconds since the call"`
	Percent   *int   `json:"percent,omitempty" jsonschema:"how much is done; does not tell the time that is left"`
	Message   string `json:"message,omitempty"`
}

type checkpointOut struct {
	operationOut
	Checkpoints []worker.Checkpoint `json:"checkpoints,omitempty"`
}

type execOut struct {
	operationOut
	execResult
}

// execResult is guest.Result with pointers for what is always present when the script ended, even if it is empty.
type execResult struct {
	Stdout    *string `json:"stdout,omitempty"`
	Stderr    string  `json:"stderr,omitempty" jsonschema:"error records and standard error of programs"`
	Failed    *bool   `json:"failed,omitempty" jsonschema:"the script stopped early, for example with a terminating error"`
	ExitCode  *int    `json:"exit_code,omitempty" jsonschema:"exit code of exit, or else of the last program that the script ran"`
	Shell     string  `json:"shell,omitempty" jsonschema:"what ran the script: powershell, bash or sh"`
	Truncated bool    `json:"truncated,omitempty" jsonschema:"the output was cut"`
}

func scriptResult(r *guest.Result) execResult {
	return execResult{Stdout: &r.Stdout, Stderr: r.Stderr, Failed: &r.Failed, ExitCode: r.ExitCode, Shell: r.Shell, Truncated: r.Truncated}
}

// operationResult is what any of the operations can return.
type operationResult struct {
	operationOut
	Tool        string              `json:"tool,omitempty" jsonschema:"the tool that started the operation"`
	VM          string              `json:"vm,omitempty"`
	Checkpoints []worker.Checkpoint `json:"checkpoints,omitempty" jsonschema:"for vm_checkpoint_create"`
	Started     string              `json:"started,omitempty"`
	changeResult
	execResult
	copyResult
	createResult
	deleteResult
}

// room returns an error when too many operations go on already.
func (o *operations) room() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for op := range maps.Values(o.kept) {
		if op.ended.IsZero() {
			n++
		}
	}
	if n >= maxUnfinished {
		return fmt.Errorf("%d operations are not finished; wait for one with vm_operation_status before you start another", n)
	}
	return nil
}

// run does the work of a call and answers within the time that agents wait: with the result or, if the work takes
// longer, with a number for vm_operation_status. work reports with watch like worker.Request.Watch.
func (d Deps) run(ctx context.Context, req *mcp.CallToolRequest, vm worker.VM, rec audit.Record, work func(ctx context.Context, watch func(percent int)) (operationResult, error)) (operationResult, error) {
	op := &operation{vm: vm.Name, rec: rec, start: time.Now(), done: make(chan struct{})}
	if c := callOf(ctx); c != nil {
		op.id, op.start = c.id, c.start
	} else {
		op.id = audit.NewCall()
	}
	// The work outlives the call, whose ctx ends with the answer. Until then a canceled call cancels it.
	workCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	op.cancel = cancel
	go func() {
		out, err := work(workCtx, func(percent int) { d.ops.watch(op, percent) })
		if err != nil {
			if cause := context.Cause(workCtx); (cause == errStopped && !errors.Is(err, guest.ErrStillRunning)) || (cause == errCopyStopped && err == context.Canceled) {
				err = cause
			}
			_ = d.record(workCtx, rec, err)
		}
		d.ops.finish(op, out, err)
		cancel(nil)
	}()
	if err := d.wait(ctx, req, op, op.start.Add(d.answerWithin())); err != nil {
		cancel(err)
		<-op.done
		return operationResult{}, err
	}
	return d.ops.answer(op, true)
}

func (d Deps) answerWithin() time.Duration { return cmp.Or(d.AnswerWithin, answerWithin) }

// wait returns when op ended, at the given time, or with an error when the call was canceled. Meanwhile it notifies
// an agent that asked for the progress.
func (d Deps) wait(ctx context.Context, req *mcp.CallToolRequest, op *operation, until time.Time) error {
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	var token any
	var tick <-chan time.Time
	if req != nil && req.Params != nil {
		token = req.Params.GetProgressToken()
	}
	if token != nil {
		ticker := time.NewTicker(d.answerWithin() / progressSteps)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-op.done:
			return nil
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-tick:
			// MCP demands a value that rises with every notification. The percentage of Hyper-V can stand still, so
			// the value is the time and the percentage is in the text.
			_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: token, Progress: time.Since(op.start).Seconds(), Message: d.ops.describe(op)})
		}
	}
}

func (o *operations) watch(op *operation, percent int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	op.begun = true
	if percent >= 0 {
		op.percent = &percent
	}
}

func (o *operations) describe(op *operation) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case !op.begun:
		return "waiting for its turn"
	case op.percent != nil:
		if op.rec.Tool == "vm_copy_to" || op.rec.Tool == "vm_copy_from" {
			return fmt.Sprintf("copying: %d%%", *op.percent)
		}
		return fmt.Sprintf("running in Hyper-V: %d%%", *op.percent)
	}
	return "running"
}

func (o *operations) finish(op *operation, out operationResult, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out.State = "done"
	op.out, op.err, op.ended = out, err, time.Now()
	if op.kept {
		o.expire(op)
	}
	close(op.done)
}

// expire limits how long and how many results are kept.
func (o *operations) expire(op *operation) {
	time.AfterFunc(o.keep, func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		delete(o.kept, op.id)
	})
	var ended []*operation
	for op := range maps.Values(o.kept) {
		if !op.ended.IsZero() {
			ended = append(ended, op)
		}
	}
	slices.SortFunc(ended, func(a, b *operation) int { return b.ended.Compare(a.ended) })
	for _, old := range ended[min(maxResults, len(ended)):] {
		delete(o.kept, old.id)
	}
}

// answer returns the result of op or, if it is not finished, its state. keep makes its number known.
func (o *operations) answer(op *operation, keep bool) (operationResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !op.ended.IsZero() {
		return op.out, op.err
	}
	if keep {
		op.kept = true
		o.kept[op.id] = op
	}
	elapsed := int(time.Since(op.start).Seconds())
	out := operationResult{operationOut: operationOut{State: "running", Operation: op.id, Elapsed: &elapsed, Percent: op.percent,
		Message: "The operation goes on. Call vm_operation_status with this operation and wait=true for its result."}}
	if !op.begun {
		out.State, out.Message = "waiting", "The operation waits for its turn and has not started. Call vm_operation_status with this operation and wait=true for its result."
	}
	return out, nil
}

var (
	errUnknownOperation = fmt.Errorf("this operation is not known; results are kept for %d minutes and only while the server or the session runs", int(keepResults.Minutes()))
	errStopped          = errors.New("the script was stopped by vm_operation_cancel; programs that it started may still run")
	errCopyStopped      = errors.New("the copy was stopped by vm_operation_cancel")
	errEnded            = errors.New("the operation has ended already; vm_operation_status returns its result")
)

func (o *operations) find(id string) (*operation, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if op := o.kept[id]; op != nil {
		return op, nil
	}
	return nil, errUnknownOperation // does not quote id, which may be text sent to the wrong tool
}

func (o *operations) finished(op *operation) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return !op.ended.IsZero()
}

func (d Deps) addOperations(s *server) {
	addTool(s, &mcp.Tool{
		Name: "vm_operation_status",
		Description: "Return the state of an operation that went on after its call was answered, or its result once it is finished. " +
			"The result is that of the tool that started the operation.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, d.operationStatus)
	addTool(s, &mcp.Tool{
		Name:        "vm_operation_cancel",
		Description: "Stop a script or file copy that goes on after its call was answered.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)},
	}, d.operationCancel)
}

type statusIn struct {
	Operation string `json:"operation" jsonschema:"number from the result of the call"`
	Wait      bool   `json:"wait,omitempty" jsonschema:"wait up to 50 seconds until the operation is finished"`
}

// admitOperation finds the operation, checks it and records the call.
func (d Deps) admitOperation(ctx context.Context, tool, id string, check func(*operation) error) (*operation, audit.Record, error) {
	rec := audit.Record{Tool: tool, Detail: "unknown operation"}
	op, err := d.ops.find(id)
	if op != nil {
		rec.VM, rec.VMID, rec.Detail = op.rec.VM, op.rec.VMID, op.id
	}
	if err == nil {
		err = check(op)
	}
	return op, rec, d.record(ctx, rec, err)
}

func (d Deps) operationStatus(ctx context.Context, req *mcp.CallToolRequest, in statusIn) (*mcp.CallToolResult, operationResult, error) {
	until := time.Now().Add(d.answerWithin())
	op, _, err := d.admitOperation(ctx, "vm_operation_status", in.Operation, func(*operation) error { return nil })
	if err != nil {
		return nil, operationResult{}, err
	}
	if in.Wait {
		if err := d.wait(ctx, req, op, until); err != nil {
			return nil, operationResult{}, err
		}
	}
	out, err := d.ops.answer(op, false)
	out.Operation, out.Tool, out.VM = op.id, op.rec.Tool, op.vm
	return nil, out, err
}

type cancelIn struct {
	Operation string `json:"operation" jsonschema:"number from vm_exec, vm_copy_to or vm_copy_from"`
}

type cancelOut struct {
	Message string `json:"message"`
}

func (d Deps) operationCancel(ctx context.Context, _ *mcp.CallToolRequest, in cancelIn) (*mcp.CallToolResult, cancelOut, error) {
	stop := errStopped
	op, rec, err := d.admitOperation(ctx, "vm_operation_cancel", in.Operation, func(op *operation) error {
		var need policy.Permission
		switch op.rec.Tool {
		case "vm_exec":
			need = policy.Exec
		case "vm_copy_to":
			need, stop = policy.CopyTo, errCopyStopped
		case "vm_copy_from":
			need, stop = policy.CopyFrom, errCopyStopped
		default:
			return errors.New("only vm_exec, vm_copy_to and vm_copy_from can be stopped")
		}
		if d.ops.finished(op) {
			return errEnded
		}
		return d.Policy.Check(need)
	})
	if err != nil {
		return nil, cancelOut{}, err
	}
	op.cancel(stop)
	select {
	case <-op.done:
	case <-ctx.Done():
		return nil, cancelOut{}, ctx.Err()
	}
	_, err = d.ops.answer(op, false)
	if !errors.Is(err, stop) {
		return nil, cancelOut{}, d.record(ctx, rec, errEnded) // it ended just before
	}
	if stop == errCopyStopped {
		if err != stop {
			return nil, cancelOut{}, d.record(ctx, rec, err)
		}
		return nil, cancelOut{"The copy was stopped."}, nil
	}
	return nil, cancelOut{"The script was stopped. Programs that it started may still run."}, nil
}
