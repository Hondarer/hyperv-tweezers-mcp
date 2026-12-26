// Package worker runs tweezers-worker, the .NET process that operates Hyper-V, and talks to it with one
// JSON message per line. The types mirror worker/Protocol.cs. Lines that tell only the progress of a request may come
// before its response.
package worker

// ProtocolVersion must equal ProtocolVersion in worker/Program.cs.
const ProtocolVersion = 5

// Request is one operation. VM is a VM ID, not a name.
type Request struct {
	ID         int64    `json:"id"`
	Op         string   `json:"op"`
	VM         string   `json:"vm,omitempty"`
	Text       string   `json:"text,omitempty"`
	Layout     string   `json:"layout,omitempty"`
	Slow       bool     `json:"slow,omitempty"`
	Checkpoint string   `json:"checkpoint,omitempty"`
	Modifiers  []uint32 `json:"modifiers,omitempty"`
	Key        uint32   `json:"key,omitempty"`
	Scancode   uint32   `json:"scancode,omitempty"` // pressed instead of Key
	Action     string   `json:"action,omitempty"`
	X          int      `json:"x,omitempty"`
	Y          int      `json:"y,omitempty"`
	Delta      int      `json:"delta,omitempty"`
	SettleMs   int      `json:"settleMs,omitempty"`
	TimeoutMs  int      `json:"timeoutMs,omitempty"`

	// Watch is called with -1 when the request is sent after it waited for its turn, and with the percentage each
	// time that Hyper-V reports a higher one. It must not block. Calls can come after Call returned for a canceled ctx.
	Watch func(percent int) `json:"-"`
}

// Response is the result of the request with the same ID.
type Response struct {
	ID          int64        `json:"id"`
	Progress    *int         `json:"progress,omitempty"` // percentage; the line is not the response
	Error       string       `json:"error"`
	Hello       *Hello       `json:"hello"`
	VMs         []VM         `json:"vms"`
	Screen      *Screen      `json:"screen"`
	Typed       string       `json:"typed"` // "characters", or the layout whose keys were pressed
	Checkpoints []Checkpoint `json:"checkpoints"`
}

// Hello is the answer to the first request.
type Hello struct {
	Protocol int `json:"protocol"`
}

// VM is a virtual machine of the host.
type VM struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

// Checkpoint is a checkpoint of a VM.
type Checkpoint struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Parent  string `json:"parent,omitempty" jsonschema:"ID of the checkpoint before this one"`
	Created string `json:"created"`
	Current bool   `json:"current" jsonschema:"the VM runs on from this checkpoint"`
	Own     bool   `json:"own" jsonschema:"created by tweezers, so that it can be deleted"`
}

// Screen is a captured screen. RGB565 is little endian without padding.
type Screen struct {
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Settled bool   `json:"settled"`
	RGB565  []byte `json:"rgb565"`
}
