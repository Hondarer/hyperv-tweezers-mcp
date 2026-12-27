package guest

import (
	"cmp"
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/Microsoft/go-winio/pkg/guid"
	"golang.org/x/crypto/ssh"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const (
	hyperVWait    = time.Second // a listener answers within milliseconds; without one Windows tries for 30 seconds
	tcpWait       = 3 * time.Second
	handshakeWait = 10 * time.Second
	keyType       = "OPENSSH PRIVATE KEY"
)

// network is how the host reaches guests.
type network struct {
	hyperV    func(ctx context.Context, vmID string) (net.Conn, error)
	tcp       func(ctx context.Context, host string) (net.Conn, error)
	neighbors func(macs []string) []netip.Addr
}

func (n network) orDefault() network {
	if n.hyperV == nil {
		n.hyperV = dialHyperV
	}
	if n.tcp == nil {
		n.tcp = func(ctx context.Context, host string) (net.Conn, error) {
			return (&net.Dialer{Timeout: tcpWait}).DialContext(ctx, "tcp", net.JoinHostPort(host, "22"))
		}
	}
	if n.neighbors == nil {
		n.neighbors = neighbors
	}
	return n
}

// These errors end vm_wait at once, because time does not remove their cause.
var (
	errNoHostKey = errors.New("the SSH server of this guest is reached over the network, and its key is not stored. While the VM runs, the user has to store the account again with: tweezers credential set VM")
	errHostKey   = errors.New("the SSH server has another key than the stored one, so nothing was sent to it. If the user has installed Linux again or changed the server, the user can store the account again with: tweezers credential set VM. Otherwise the user should find out which computer answered")
	errRefused   = errors.New("the SSH server refused the stored account. Check the user name and the password or key, and whether the server permits this way to sign in; do not repeat it, because the server may lock out the host")
)

func final(err error) bool {
	return errors.Is(err, errNoHostKey) || errors.Is(err, errHostKey) || errors.Is(err, errRefused) || errors.Is(err, errStoredKey)
}

var (
	errStoredKey = errors.New("the stored private key cannot be read; the user has to store the account again")
	// It can be a guest that is still starting, so vm_wait goes on.
	errNoSocket = errors.New("this Linux guest does not offer SSH over a Hyper-V socket, or not yet. The account of a template is used only there, because the key of a new SSH server is not known. " +
		"If the guest has started, the user has to set up the socket in the template (see tweezers_help linux), or store an account for this VM with: tweezers credential set VM")
	errUnreachable = errors.New("no SSH server of this guest answered. Check that it runs and that its firewall lets port 22 through. " +
		"If the address of the guest is not found, the user can store it with tweezers credential set --address, or set up the Hyper-V socket (see tweezers_help linux)")
)

// dialHyperV connects through a Hyper-V socket. The connection needs no network, and only the VM with this ID can answer.
func dialHyperV(ctx context.Context, vmID string) (net.Conn, error) {
	id, err := guid.FromString(vmID)
	if err != nil {
		return nil, err
	}
	type result struct {
		conn net.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		conn, err := winio.Dial(ctx, &winio.HvsockAddr{VMID: id, ServiceID: winio.VsockServiceID(22)})
		done <- result{conn, err}
	}()
	timer := time.NewTimer(hyperVWait)
	defer timer.Stop()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.conn, nil
	case <-timer.C:
		err = errors.New("no answer")
	case <-ctx.Done():
		err = ctx.Err()
	}
	// Dial goes on for up to 30 seconds whatever ctx says.
	go func() {
		if r := <-done; r.err == nil {
			r.conn.Close()
		}
	}()
	return nil, err
}

// addresses returns where the guest may be: first what the user stored, then what the guest reports, and then what the
// host has seen for the network adapters of the VM.
func (g *Guests) addresses(ctx context.Context, vm worker.VM, stored string) []string {
	var hosts []string
	if stored != "" {
		hosts = append(hosts, stored)
	}
	res, err := g.Worker.Call(ctx, worker.Request{Op: "info", VM: vm.ID})
	if err != nil || res.Info == nil {
		return hosts
	}
	var found []netip.Addr
	if res.Info.Guest != nil {
		for _, a := range res.Info.Guest.Addresses {
			if ip, err := netip.ParseAddr(a); err == nil {
				found = append(found, ip)
			}
		}
	}
	var macs []string
	for _, n := range res.Info.Networks {
		if strings.Trim(n.MAC, "0") != "" {
			macs = append(macs, strings.ToUpper(n.MAC))
		}
	}
	if len(macs) > 0 {
		found = append(found, g.network.orDefault().neighbors(macs)...)
	}
	found = slices.DeleteFunc(found, func(ip netip.Addr) bool {
		return !ip.IsGlobalUnicast() // this leaves out link-local addresses, which need the adapter of the host as well
	})
	slices.SortStableFunc(found, func(a, b netip.Addr) int { return cmp.Compare(a.BitLen(), b.BitLen()) })
	for _, ip := range found {
		if !slices.Contains(hosts, ip.String()) {
			hosts = append(hosts, ip.String())
		}
	}
	return hosts[:min(len(hosts), 5)]
}

// signIn opens an SSH connection to a Linux guest. It offers the account to one server at most.
func (g *Guests) signIn(ctx context.Context, vm worker.VM, c cred.Credential) (*ssh.Client, error) {
	auth := ssh.Password(c.Password)
	if len(c.Key) > 0 {
		signer, err := ssh.ParsePrivateKey(pem.EncodeToMemory(&pem.Block{Type: keyType, Bytes: c.Key}))
		if err != nil {
			return nil, errStoredKey
		}
		auth = ssh.PublicKeys(signer)
	}
	config := func() *ssh.ClientConfig { return &ssh.ClientConfig{User: c.User, Auth: []ssh.AuthMethod{auth}} }
	n := g.network.orDefault()
	if conn, err := n.hyperV(ctx, vm.ID); err == nil {
		cfg := config()
		// The ID of the VM names the other end, and only its administrator can listen on a port below 1024.
		cfg.HostKeyCallback = ssh.InsecureIgnoreHostKey()
		// No other way is tried when this one fails: a wrong password would be sent twice, and servers lock out
		// hosts after a few failures.
		return handshake(ctx, conn, cfg)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if c.Shared {
		return nil, errNoSocket
	}
	if c.HostKey == "" {
		return nil, errNoHostKey
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c.HostKey))
	if err != nil {
		return nil, errNoHostKey
	}
	result := errUnreachable
	for _, host := range g.addresses(ctx, vm, c.Address) {
		conn, err := n.tcp(ctx, host)
		if err != nil {
			continue
		}
		cfg := config()
		// A server has keys of several types and shows one that the client asks for.
		cfg.HostKeyAlgorithms = algorithms(key.Type())
		var other atomic.Bool
		check := ssh.FixedHostKey(key)
		cfg.HostKeyCallback = func(name string, addr net.Addr, k ssh.PublicKey) error {
			err := check(name, addr, k)
			other.Store(err != nil)
			return err
		}
		client, err := handshake(ctx, conn, cfg)
		if err == nil || errors.Is(err, errRefused) {
			return client, err
		}
		// Another computer may have the address by now, and a server without a key of this type is another one too.
		if other.Load() || strings.Contains(err.Error(), "no common algorithm for host key") {
			result = errHostKey
		} else if !errors.Is(result, errHostKey) {
			result = err
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, result
}

func algorithms(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{keyType}
}

// handshake signs in on conn and closes it when that fails.
func handshake(parent context.Context, conn net.Conn, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	ctx, cancel := context.WithTimeout(parent, handshakeWait)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	c, chans, reqs, err := ssh.NewClientConn(conn, "guest", cfg)
	if !stop() && err == nil {
		c.Close()
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		if parent.Err() != nil {
			return nil, parent.Err()
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, errRefused
		}
		return nil, fmt.Errorf("the SSH connection to the guest failed: %w", err)
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// HostKey is the key that an SSH server showed.
type HostKey struct {
	Key         string // as in authorized_keys
	Fingerprint string
	// Certain is true when only the VM itself can have shown the key.
	Certain bool
}

// HostKey asks the SSH server of a Linux guest for its key without signing in. It fails when none answers.
func (g *Guests) HostKey(ctx context.Context, vm worker.VM, address string) (HostKey, error) {
	n := g.network.orDefault()
	conn, err := n.hyperV(ctx, vm.ID)
	certain := err == nil
	if !certain {
		for _, host := range g.addresses(ctx, vm, address) {
			if conn, err = n.tcp(ctx, host); err == nil {
				break
			}
		}
		if err != nil || conn == nil {
			return HostKey{}, errUnreachable
		}
	}
	defer conn.Close()
	var shown atomic.Value
	enough := errors.New("the key is known")
	// Ed25519 comes first because its key is the same everywhere; the library prefers the others.
	all := ssh.SupportedAlgorithms().HostKeys
	cfg := &ssh.ClientConfig{HostKeyAlgorithms: append([]string{ssh.KeyAlgoED25519}, slices.DeleteFunc(slices.Clone(all), func(a string) bool {
		return a == ssh.KeyAlgoED25519 || strings.Contains(a, "-cert-")
	})...)}
	cfg.HostKeyCallback = func(_ string, _ net.Addr, k ssh.PublicKey) error {
		shown.Store(HostKey{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))), ssh.FingerprintSHA256(k), certain})
		return enough
	}
	if client, err := handshake(ctx, conn, cfg); err == nil {
		client.Close()
	}
	if k, ok := shown.Load().(HostKey); ok {
		return k, nil
	}
	return HostKey{}, errors.New("the SSH server of this guest did not show its key")
}

// ErrPassphrase tells that a private key needs its passphrase.
var ErrPassphrase = errors.New("the private key has a passphrase")

// ParseKey turns the content of a private key file into the form of cred.Credential.Key, without the passphrase.
func ParseKey(file, passphrase []byte) ([]byte, error) {
	var key any
	var err error
	if passphrase == nil {
		key, err = ssh.ParseRawPrivateKey(file)
	} else {
		key, err = ssh.ParseRawPrivateKeyWithPassphrase(file, passphrase)
	}
	var missing *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &missing):
		return nil, ErrPassphrase
	case err != nil && passphrase != nil:
		return nil, errors.New("the private key cannot be opened with this passphrase")
	case err != nil:
		return nil, errors.New("the file holds no private key in the format of OpenSSH or PEM")
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return nil, errors.New("this type of private key is not supported; use Ed25519, ECDSA or RSA")
	}
	return block.Bytes, nil
}
