package guest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// These must never be seen anywhere but in the encrypted connection.
const (
	testPassword = "s3cret-password"
	testScript   = "echo s3cret-script"
)

// linux is an SSH server that plays the part of a Linux guest. Its files are in memory. The scripts themselves run only
// in real guests.
type linux struct {
	key ssh.Signer
	net.Listener
	mu        sync.Mutex
	passwords []string // that arrived
	commands  []string
	files     map[string][]byte
	uid       string
	sudo      string // password that sudo wants; empty wants none
	run       func(script string, out, errOut io.Writer) uint32
	stopped   chan struct{} // closed by the script that stops the group 4711
	corrupt   bool
	noise     string // what the login shell writes first
}

func signer(t *testing.T) ssh.Signer {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newLinux(t *testing.T) *linux {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &linux{key: signer(t), Listener: l, files: map[string][]byte{}, uid: "1000", stopped: make(chan struct{})}
	t.Cleanup(func() { l.Close() })
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.passwords = append(s.passwords, string(p))
			if string(p) != testPassword {
				return nil, errors.New("wrong")
			}
			return nil, nil
		},
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil },
	}
	cfg.AddHostKey(s.key)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(conn, cfg)
		}
	}()
	return s
}

func (s *linux) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for c := range chans {
		ch, reqs, err := c.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range reqs {
				var p struct{ Command string }
				if r.Type != "exec" || ssh.Unmarshal(r.Payload, &p) != nil {
					r.Reply(false, nil)
					continue
				}
				r.Reply(true, nil)
				go func() {
					status := s.exec(p.Command, ch)
					ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
					ch.Close()
				}()
			}
		}()
	}
}

func (s *linux) exec(command string, ch ssh.Channel) uint32 {
	s.mu.Lock()
	s.commands = append(s.commands, command)
	s.mu.Unlock()
	fmt.Fprint(ch, s.noise, begin, "\n")
	fmt.Fprint(ch.Stderr(), s.noise, begin, "\n")
	in := bufio.NewReader(ch)
	line := func() string { l, _ := in.ReadString('\n'); return strings.TrimSuffix(l, "\n") }
	file := func(name string) ([]byte, bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		b, ok := s.files[name]
		return b, ok
	}
	has := func(script string) bool { return strings.Contains(command, script+"'") }
	allowed := func() bool { return !strings.Contains(command, "sudo -S") || s.sudo == "" || line() == s.sudo }
	switch {
	case has(findShell):
		fmt.Fprintf(ch, "bash\n%s\n", s.uid)
	case has("exec " + sudoPassword + "true"), has("exec " + sudoNone + "true"):
		if s.sudo != "" && (!strings.Contains(command, "sudo -S") || line() != s.sudo) {
			return 1
		}
	case has(stopGroup):
		if !strings.Contains(command, "tweezers 4711'") || !allowed() {
			return 1
		}
		close(s.stopped)
	case has(runScript):
		fmt.Fprintln(ch, 4711)
		if !allowed() {
			return 1
		}
		if has(runSudoScript) {
			_, mark, _ := strings.Cut(command, `-c "$0" tweezers `)
			mark, _, _ = strings.Cut(mark, "'")
			for line() != mark {
			}
		}
		b, _ := io.ReadAll(in)
		return s.run(string(b), ch, ch.Stderr())
	case has(upload):
		p, temp, mode := line(), line(), line()
		if _, ok := file(p); ok && mode == "keep" {
			fmt.Fprintln(ch, "exists")
			return 0
		}
		if strings.HasPrefix(p, "/locked/") {
			fmt.Fprintf(ch.Stderr(), "/bin/sh: 1: cannot create %s:\n Permission denied\n", temp)
			return 2
		}
		s.mu.Lock()
		s.files[temp] = nil
		s.mu.Unlock()
		b, _ := io.ReadAll(in)
		if s.corrupt && len(b) > 0 {
			b[0]++
		}
		s.mu.Lock()
		if _, ok := s.files[temp]; ok { // it may be deleted meanwhile
			s.files[temp] = b
		}
		s.mu.Unlock()
		fmt.Fprintln(ch, "done")
	case has(rename):
		p, temp, mode := line(), line(), line()
		if _, ok := file(p); ok && mode == "keep" {
			fmt.Fprintln(ch, "exists")
			return 0
		}
		s.mu.Lock()
		s.files[p] = s.files[temp]
		delete(s.files, temp)
		s.mu.Unlock()
		fmt.Fprintln(ch, "done")
	case has(remove):
		s.mu.Lock()
		delete(s.files, line())
		s.mu.Unlock()
	case has(size):
		p := line()
		b, ok := file(p)
		if !ok {
			fmt.Fprintln(ch.Stderr(), "cannot open", p)
			return 2
		}
		fmt.Fprintln(ch, len(b))
	case has(download), has(sum):
		b, _ := file(line())
		n, _ := strconv.Atoi(line())
		b = slices.Clone(b[:min(n, len(b))])
		if has(sum) {
			fmt.Fprintf(ch, "%x  -\n", sha256.Sum256(b))
			return 0
		}
		if s.corrupt {
			b[0]++
		}
		ch.Write(b)
	default:
		return 127
	}
	return 0
}

// fakeWorker answers for a VM with the given kernel.
type fakeWorker struct {
	kernel string
	info   worker.Info
}

func (f fakeWorker) Call(_ context.Context, r worker.Request) (*worker.Response, error) {
	if r.Op == "status" {
		return &worker.Response{Status: &worker.Status{State: "running", Kernel: f.kernel}}, nil
	}
	return &worker.Response{Info: &f.info}, nil
}

var errNoWay = errors.New("no way")

// host returns Guests whose Hyper-V socket or network leads to the servers.
func host(c cred.Credential, hyperV *linux, tcp map[string]*linux, tried *[]string) *Guests {
	dial := func(s *linux) (net.Conn, error) {
		if s == nil {
			return nil, errNoWay
		}
		return net.Dial("tcp", s.Addr().String())
	}
	return &Guests{
		Worker: fakeWorker{"linux", worker.Info{
			Guest:    &worker.Guest{Addresses: []string{"fe80::1", "2001:db8::1", "192.0.2.1", "nonsense"}},
			Networks: []worker.Network{{MAC: "000000000000"}, {MAC: "00155d010203"}}}},
		Account: func(worker.VM) (cred.Credential, error) { return c, nil },
		network: network{
			hyperV: func(context.Context, string) (net.Conn, error) { return dial(hyperV) },
			tcp: func(_ context.Context, host string) (net.Conn, error) {
				*tried = append(*tried, host)
				return dial(tcp[host])
			},
			neighbors: func(macs []string) []netip.Addr {
				if !slices.Equal(macs, []string{"00155D010203"}) {
					panic(macs)
				}
				return []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("169.254.0.1")}
			},
		},
	}
}

func hostKeyOf(s *linux) cred.SSH {
	return cred.SSH{HostKey: string(ssh.MarshalAuthorizedKey(s.key.PublicKey()))}
}

var linuxVM = worker.VM{ID: "00000000-0000-0000-0000-000000000002", Name: "linux", State: "running"}

func TestSignIn(t *testing.T) {
	account := cred.Credential{VMID: linuxVM.ID, User: "u", Password: testPassword}
	good, other := newLinux(t), newLinux(t)
	stored := account
	stored.SSH = hostKeyOf(good)
	named := stored
	named.Address = "guest.example"
	wrong := stored
	wrong.Password = "wrong"
	shared := account
	shared.Shared = true
	rsaServer := newLinux(t)
	for _, tt := range []struct {
		name     string
		account  cred.Credential
		hyperV   *linux
		tcp      map[string]*linux
		tried    []string
		err      error
		arrived  int // passwords at good
		terminal bool
	}{
		{"Hyper-V socket", account, good, nil, nil, nil, 1, false},
		{"Hyper-V socket, wrong password", wrong, good, map[string]*linux{"192.0.2.1": good}, nil, errRefused, 1, true},
		{"no stored key", account, nil, map[string]*linux{"192.0.2.1": good}, nil, errNoHostKey, 0, true},
		{"template, no socket yet", shared, nil, map[string]*linux{"192.0.2.1": good}, nil, errNoSocket, 0, false},
		{"template, Hyper-V socket", shared, good, nil, nil, nil, 1, false},
		{"order", named, nil, map[string]*linux{"2001:db8::1": good}, []string{"guest.example", "192.0.2.1", "192.0.2.2", "2001:db8::1"}, nil, 1, false},
		{"another computer has the address", stored, nil, map[string]*linux{"192.0.2.1": other, "192.0.2.2": good}, []string{"192.0.2.1", "192.0.2.2"}, nil, 1, false},
		{"only another computer", stored, nil, map[string]*linux{"192.0.2.1": other}, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, errHostKey, 0, true},
		{"network, wrong password", wrong, nil, map[string]*linux{"192.0.2.1": good, "192.0.2.2": good}, []string{"192.0.2.1"}, errRefused, 1, true},
		{"nobody", stored, nil, nil, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, errUnreachable, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			good.passwords, other.passwords = nil, nil
			var tried []string
			g := host(tt.account, tt.hyperV, tt.tcp, &tried)
			retry, err := g.Ready(t.Context(), linuxVM)
			if !errors.Is(err, tt.err) || retry != (tt.err != nil && !tt.terminal) {
				t.Errorf("Ready = %t, %v", retry, err)
			}
			if !slices.Equal(tried, tt.tried) {
				t.Errorf("tried %q", tried)
			}
			if len(good.passwords) != tt.arrived || len(other.passwords) != 0 || err != nil && strings.Contains(err.Error(), tt.account.Password+" ") {
				t.Errorf("passwords arrived: %d, %d; %v", len(good.passwords), len(other.passwords), err)
			}
		})
	}

	// A server that has several keys must show the type that is stored.
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rsaServer.key, _ = ssh.NewSignerFromKey(key)
	stored.SSH = hostKeyOf(rsaServer)
	if _, err := host(stored, nil, map[string]*linux{"192.0.2.1": good}, new([]string)).Ready(t.Context(), linuxVM); !errors.Is(err, errHostKey) {
		t.Errorf("a server without a key of the stored type: %v", err)
	}
}

func TestHostKey(t *testing.T) {
	s := newLinux(t)
	want := strings.TrimSpace(hostKeyOf(s).HostKey)
	for _, hyperV := range []*linux{s, nil} {
		k, err := host(cred.Credential{}, hyperV, map[string]*linux{"192.0.2.2": s}, new([]string)).HostKey(t.Context(), linuxVM, "")
		if err != nil || k.Key != want || k.Certain != (hyperV != nil) || k.Fingerprint != ssh.FingerprintSHA256(s.key.PublicKey()) {
			t.Errorf("HostKey = %+v, %v", k, err)
		}
	}
	if _, err := host(cred.Credential{}, nil, nil, new([]string)).HostKey(t.Context(), linuxVM, ""); err == nil {
		t.Error("nobody answered, but there is a key")
	}
	if len(s.passwords) != 0 {
		t.Error("a password was sent")
	}
}

func TestParseKey(t *testing.T) {
	big, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatal(err)
	}
	_, small, _ := ed25519.GenerateKey(rand.Reader)
	for name, key := range map[string]any{"rsa": big, "ed25519": small} {
		plain, _ := ssh.MarshalPrivateKey(key, "a comment")
		locked, _ := ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte("open"))
		a, err := ParseKey(pem.EncodeToMemory(plain), nil)
		if err != nil || len(a) > 2560 {
			t.Errorf("%s: %d bytes, %v", name, len(a), err)
		}
		if _, err := ParseKey(pem.EncodeToMemory(locked), nil); err != ErrPassphrase {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := ParseKey(pem.EncodeToMemory(locked), []byte("wrong-passphrase")); err == nil || strings.Contains(err.Error(), "wrong-passphrase") {
			t.Errorf("%s: %v", name, err)
		}
		b, err := ParseKey(pem.EncodeToMemory(locked), []byte("open"))
		if err != nil {
			t.Fatal(name, err)
		}
		s := newLinux(t)
		account := cred.Credential{VMID: linuxVM.ID, User: "u", Password: testPassword, Key: b}
		if _, err := host(account, s, nil, new([]string)).Ready(t.Context(), linuxVM); err != nil || len(s.passwords) != 0 {
			t.Errorf("%s: sign-in with the key: %v; %d passwords arrived", name, err, len(s.passwords))
		}
	}
	if _, err := ParseKey([]byte("no key s3cret"), nil); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("no key: %v", err)
	}
}

func TestNeighbors(t *testing.T) {
	if got := neighbors([]string{"0123456789AB"}); len(got) != 0 {
		t.Errorf("an adapter that does not exist has the addresses %v", got)
	}
}

func TestShell(t *testing.T) {
	password := cred.Credential{VMID: linuxVM.ID, User: "u", Password: testPassword}
	keyOnly := cred.Credential{VMID: linuxVM.ID, User: "u", Key: keyBytes(t)}
	for _, tt := range []struct {
		name          string
		account       cred.Credential
		uid, needs    string // of sudo
		sudo          bool
		err, contains string
	}{
		{"plain", password, "1000", testPassword, false, "", ""},
		{"key", keyOnly, "1000", "", false, "", ""},
		{"sudo", password, "1000", testPassword, true, "", sudoPassword},
		{"sudo without a password", password, "1000", "", true, "", sudoPassword},
		{"sudo with a key", keyOnly, "1000", "", true, "", sudoNone},
		{"sudo as root", password, "0", testPassword, true, "", ""},
		{"sudo refuses", password, "1000", "another", true, "sudo refused", ""},
		{"sudo needs a password", keyOnly, "1000", "x", true, "sudo needs a password", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newLinux(t)
			s.uid, s.sudo, s.noise = tt.uid, tt.needs, "hello from .bashrc\n"
			var got string
			s.run = func(script string, out, errOut io.Writer) uint32 {
				got = script
				fmt.Fprint(out, "日本語\n\n", strings.Repeat("x", MaxOutput))
				fmt.Fprint(errOut, "\nproblem\n")
				return 3
			}
			begun := false
			r, err := host(tt.account, s, nil, new([]string)).Exec(t.Context(), linuxVM, Script{testScript + "\r\necho 2", tt.sudo, 20 * time.Second}, func() { begun = true })
			for _, c := range s.commands {
				if strings.Contains(c, "s3cret") {
					t.Errorf("a secret is in the command %q", c)
				}
			}
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) || strings.Contains(err.Error(), "s3cret") || got != "" {
					t.Errorf("err = %v; the script ran: %t", err, got != "")
				}
				return
			}
			if err != nil || !begun {
				t.Fatalf("Exec: %v, begun %t", err, begun)
			}
			if got != testScript+"\necho 2" {
				t.Errorf("the guest got %q", got)
			}
			if r.Shell != "bash" || r.Failed || r.ExitCode == nil || *r.ExitCode != 3 || !r.Truncated || !strings.HasPrefix(r.Stdout, "日本語\n\nxxx") || len([]rune(r.Stdout)) != MaxOutput || strings.TrimPrefix(r.Stderr, "\n") != "problem" {
				t.Errorf("result: %s %v %v %t %.20q %q", r.Shell, r.Failed, r.ExitCode, r.Truncated, r.Stdout, r.Stderr)
			}
			if last := s.commands[len(s.commands)-1]; !strings.Contains(last, tt.contains) || tt.contains == "" && strings.Contains(last, "sudo") {
				t.Errorf("command %q", last)
			}
		})
	}
}

func keyBytes(t *testing.T) []byte {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	b, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes
}

func TestShellStop(t *testing.T) {
	for _, sudo := range []bool{false, true} {
		for _, works := range []bool{true, false} {
			t.Run(fmt.Sprintf("sudo=%t works=%t", sudo, works), func(t *testing.T) {
				s := newLinux(t)
				s.sudo = testPassword
				ctx, cancel := context.WithCancel(t.Context())
				s.run = func(_ string, out, _ io.Writer) uint32 {
					fmt.Fprintln(out, "working")
					if !works {
						s.Close() // no second connection
					}
					cancel()
					<-s.stopped
					return 143
				}
				start := time.Now()
				_, err := host(cred.Credential{VMID: linuxVM.ID, User: "u", Password: testPassword}, s, nil, new([]string)).
					Exec(ctx, linuxVM, Script{testScript, sudo, time.Minute}, func() {})
				if !errors.Is(err, context.Canceled) || errors.Is(err, ErrStillRunning) == works || time.Since(start) > 10*time.Second {
					t.Errorf("err = %v after %s", err, time.Since(start))
				}
				if !works {
					close(s.stopped)
				}
			})
		}
	}
}

func TestKernel(t *testing.T) {
	g := host(cred.Credential{VMID: "00000000-0000-0000-0000-000000000001", User: "u", Password: "p"}, nil, nil, new([]string))
	for _, tt := range []struct {
		kernel, path, want string
		sudo, retry        bool
	}{
		{"", "/tmp/x", "key_value", false, true},
		{"other", "/tmp/x", "neither Windows nor Linux", false, false},
		{"windows", "/tmp/x", "must start with a drive", true, false},
		{"linux", `C:\x`, "must start with /", false, true},
	} {
		g.Worker = fakeWorker{kernel: tt.kernel}
		if _, err := g.Copy(t.Context(), linuxVM, Transfer{GuestPath: tt.path}, func(int) {}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: copy: %v", tt.kernel, err)
		}
		if tt.kernel == "windows" {
			if _, err := g.Exec(t.Context(), linuxVM, Script{"1", tt.sudo, time.Second}, func() {}); err == nil || !strings.Contains(err.Error(), "only for Linux") {
				t.Errorf("sudo in Windows: %v", err)
			}
		} else if tt.kernel != "linux" {
			if retry, err := g.Ready(t.Context(), linuxVM); err == nil || retry != tt.retry {
				t.Errorf("%q: Ready = %t, %v", tt.kernel, retry, err)
			}
		}
	}
}

func TestShellCopy(t *testing.T) {
	const guestPath = "/srv/a file 日本語"
	for _, to := range []bool{true, false} {
		for _, what := range []string{"copy", "empty", "overwrite", "exists", "race", "cancel", "limit", "hash", "refused"} {
			t.Run(fmt.Sprintf("to=%t/%s", to, what), func(t *testing.T) {
				t.Parallel()
				s, dir := newLinux(t), t.TempDir()
				local := filepath.Join(dir, "host")
				data := bytes.Repeat([]byte{0, 255, 17, '\n'}, 200000)
				if what == "empty" {
					data = nil
				}
				original := []byte("original")
				tr := Transfer{Folder: dir, Relative: "host", GuestPath: guestPath, To: to, Limit: int64(len(data)), Overwrite: what == "overwrite"}
				putLocal := func(b []byte) {
					if err := os.WriteFile(local, b, 0600); err != nil {
						t.Error(err)
					}
				}
				putGuest := func(b []byte) { s.mu.Lock(); s.files[guestPath] = b; s.mu.Unlock() }
				put, putOther := putLocal, putGuest
				if !to {
					put, putOther = putOther, put
				}
				put(data)
				s.noise = "noise\n"
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				switch what {
				case "overwrite", "exists":
					putOther(original)
				case "limit":
					tr.Limit--
				case "hash":
					s.corrupt = true
				case "refused":
					tr.GuestPath = "/locked/file"
				}
				once := false
				watch := func(p int) {
					if p == 0 || p == 100 || once {
						return
					}
					once = true
					switch what {
					case "cancel":
						cancel()
					case "race":
						putOther(original)
					}
				}
				g := host(cred.Credential{VMID: linuxVM.ID, User: "u", Password: testPassword}, s, nil, new([]string))
				r, err := g.copyShell(ctx, linuxVM, cred.Credential{User: "u", Password: testPassword}, tr, watch, 30*time.Second)
				var got []byte
				var there bool
				if to {
					s.mu.Lock()
					got, there = s.files[tr.GuestPath]
					s.mu.Unlock()
				} else {
					b, e := os.ReadFile(local)
					got, there = b, e == nil
				}
				switch what {
				case "copy", "overwrite", "empty":
					if err != nil || !there || !bytes.Equal(got, data) || r.Bytes != int64(len(data)) || r.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
						t.Errorf("copy = %+v, %v; %d bytes", r, err, len(got))
					}
				case "race", "exists":
					if !errors.Is(err, exists) || !bytes.Equal(got, original) {
						t.Errorf("destination was replaced: %v", err)
					}
				case "refused":
					if err == nil || !strings.Contains(err.Error(), "the guest could not copy the file: ") || there {
						t.Errorf("copy = %v", err)
					}
				default:
					want := map[string]error{"cancel": context.Canceled, "limit": tooLarge, "hash": mismatch}[what]
					if !errors.Is(err, want) || there || strings.Contains(err.Error(), "may remain") {
						t.Errorf("copy = %v, there %t", err, there)
					}
				}
				s.mu.Lock()
				defer s.mu.Unlock()
				for name := range s.files {
					if strings.HasSuffix(name, ".tmp") {
						t.Errorf("left %s in the guest", name)
					}
				}
				for _, c := range s.commands {
					if strings.Contains(c, "/srv") {
						t.Errorf("the path is in the command %q", c)
					}
				}
				if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
					t.Errorf("left %q", left)
				}
			})
		}
	}
}
