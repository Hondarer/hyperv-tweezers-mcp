// Package worker runs tweezers-worker, the .NET process that operates Hyper-V, and talks to it with one
// JSON message per line. The types mirror worker/Protocol.cs. Lines that tell only the progress of a request may come
// before its response.
package worker

// ProtocolVersion must equal ProtocolVersion in worker/Program.cs.
const ProtocolVersion = 8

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
	ToX        int      `json:"toX,omitempty"` // end of a drag
	ToY        int      `json:"toY,omitempty"`
	Since      string   `json:"since,omitempty"`  // Screen.ID of the screen to compare with
	Region     *Region  `json:"region,omitempty"` // part of the screen that is compared; the whole screen without it

	// Expect is what the device holds according to the caller: the path of the ISO or the ID of the switch, or empty.
	// The worker refuses a change when the device holds something else by now.
	Device string `json:"device,omitempty"` // ID of a DVD drive or a network adapter; for dvd empty adds a drive
	Expect string `json:"expect,omitempty"`
	Path   string `json:"path,omitempty"`   // of the ISO to insert; empty ejects
	Switch string `json:"switch,omitempty"` // ID of the switch to connect to; empty disconnects

	CPU       int     `json:"cpu,omitempty"`    // 0 leaves the processors as they are
	Memory    *Memory `json:"memory,omitempty"` // all settings, also those that stay
	TimeoutMs int     `json:"timeoutMs,omitempty"`

	Create *Creation `json:"create,omitempty"`

	// Watch is called with -1 when the request is sent after it waited for its turn, and with the percentage each
	// time that Hyper-V reports a higher one. It must not block. Calls can come after Call returned for a canceled ctx.
	Watch func(percent int) `json:"-"`

	// Ended is called once when the worker is done with the request, also when it was never sent or the worker ended.
	// It can come after Call returned for a canceled ctx.
	Ended func() `json:"-"`
}

// Creation is a VM to create. The caller checked the values and holds the files open.
type Creation struct {
	Name       string `json:"name"`
	Folder     string `json:"folder"`             // existing and empty; its name becomes a part of the mark
	Template   string `json:"template,omitempty"` // its name, for the mark
	Source     string `json:"source,omitempty"`   // virtual disk of the template; empty creates an empty disk
	FullCopy   bool   `json:"fullCopy,omitempty"` // of Source, instead of a differencing disk
	DiskGB     int    `json:"diskGb,omitempty"`
	ISO        string `json:"iso,omitempty"`
	Generation int    `json:"generation"`
	SecureBoot string `json:"secureBoot"` // windows, linux or off
	TPM        bool   `json:"tpm,omitempty"`
	CPU        int    `json:"cpu"`
	MemoryMB   int    `json:"memoryMb"`
	Switch     string `json:"switch,omitempty"` // ID; empty leaves the adapter unconnected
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
	Changed     *bool        `json:"changed"`
	Status      *Status      `json:"status"`
	Info        *Info        `json:"info"`
	Switches    []Switch     `json:"switches"`
	Host        *Host        `json:"host"`
	Image       *Disk        `json:"image"`
	Created     string       `json:"created"` // ID of the new VM
}

// Region is a part of the screen in pixels.
type Region struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Status is what tells whether a VM is ready. It is quick to read.
type Status struct {
	State     string `json:"state"`
	Heartbeat string `json:"heartbeat"`         // ok, no_contact, error, off (not running, or the service is disabled)
	Started   string `json:"started,omitempty"` // RFC 3339 with seconds; only while the VM runs or is paused
	Uptime    int64  `json:"uptimeSeconds,omitempty"`
	Kernel    string `json:"kernel,omitempty"` // windows, linux or other; empty while it is not known
}

// Info describes a VM. Unavailable names the fields of it that could not be read.
type Info struct {
	Status
	Generation  int         `json:"generation"`
	Version     string      `json:"version"`
	CPU         int         `json:"cpu"`
	Memory      Memory      `json:"memory"`
	Assigned    int         `json:"assignedMemoryMb"` // now, while the VM runs
	Services    []Service   `json:"services"`
	Networks    []Network   `json:"networks"`
	Disks       []Disk      `json:"disks"`
	DVDs        []DVD       `json:"dvds"`
	Checkpoints Checkpoints `json:"checkpoints"`
	Guest       *Guest      `json:"guest"`
	Unavailable []string    `json:"unavailable"`
}

// Memory holds the memory settings. With static memory all three sizes are the same.
type Memory struct {
	Mode      string `json:"mode"` // dynamic or static
	StartupMB int    `json:"startupMb"`
	MinimumMB int    `json:"minimumMb"`
	MaximumMB int    `json:"maximumMb"`
}

// Service is an integration service.
type Service struct {
	Name    string `json:"name"` // heartbeat, shutdown, time, key_value, vss or guest_service
	Enabled bool   `json:"enabled"`
}

// Network is a network adapter.
type Network struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SwitchID   string `json:"switchId"` // empty when it is not connected
	SwitchName string `json:"switchName"`
	MAC        string `json:"mac"` // 12 hexadecimal digits, to find the address of the guest
}

// Disk is a virtual hard disk or a disk of the host. Its path stays in the worker.
type Disk struct {
	Type      string `json:"type"` // fixed, dynamic, differencing or physical
	MaxBytes  int64  `json:"maxBytes"`
	FileBytes int64  `json:"fileBytes"`
}

// DVD is a DVD drive. The path is for the policy: an agent sees it only when its folder is allowed.
type DVD struct {
	ID   string `json:"id"`
	Path string `json:"path"` // empty when the drive is empty
}

// Checkpoints tells how Hyper-V makes checkpoints of a VM.
type Checkpoints struct {
	Type      string `json:"type"` // disabled, production, production_only or standard
	Automatic bool   `json:"automatic"`
}

// Guest is what the guest reports about itself. A program in the guest can change it.
type Guest struct {
	OSName       string   `json:"osName"`
	OSVersion    string   `json:"osVersion"`
	ComputerName string   `json:"computerName"`
	Addresses    []string `json:"addresses"`
}

// Switch is a virtual switch of the host.
type Switch struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Host is what creating a VM needs to know about the host.
type Host struct {
	DiskFolder string `json:"diskFolder"` // for virtual disks, in the settings of Hyper-V
	TPM        bool   `json:"tpm"`        // it has a certificate for virtual TPMs
}

// Hello is the answer to the first request.
type Hello struct {
	Protocol int `json:"protocol"`
	// Version is that of the build. Older workers do not tell it.
	Version string `json:"version"`
}

// VM is a virtual machine of the host.
type VM struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Mark holds the lines that tweezers wrote into the notes; see Created. Folder is only there with it.
	Mark   string `json:"mark,omitempty"`
	Folder string `json:"folder,omitempty"`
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
	ID      string `json:"id"` // for Request.Since; the worker keeps the newest screens
	RGB565  []byte `json:"rgb565"`
}
