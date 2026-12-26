package guest

import (
	"encoding/hex"
	"net/netip"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi     = windows.NewLazySystemDLL("iphlpapi.dll")
	getNeighbors = iphlpapi.NewProc("GetIpNetTable2")
	freeTable    = iphlpapi.NewProc("FreeMibTable")
)

// neighbor is MIB_IPNET_ROW2.
type neighbor struct {
	family  uint16
	_       uint16   // port
	v4      [4]byte  // IPv6: flow information
	v6      [16]byte // IPv4: zero
	_       uint32   // scope
	_       uint32   // interface index
	_       uint64   // interface LUID
	mac     [32]byte
	macSize uint32
	state   uint32
	_       uint32 // flags
	_       uint32 // time
}

const stateProbe = 2 // the states below it have no answer yet

// neighbors returns the addresses that the host has seen for network adapters. The MAC addresses have 12 hexadecimal
// digits in upper case.
func neighbors(macs []string) []netip.Addr {
	var table *struct {
		n     uint32
		_     uint32
		first neighbor
	}
	if r, _, _ := getNeighbors.Call(windows.AF_UNSPEC, uintptr(unsafe.Pointer(&table))); r != 0 || table == nil {
		return nil
	}
	defer freeTable.Call(uintptr(unsafe.Pointer(table)))
	var found []netip.Addr
	for _, row := range unsafe.Slice(&table.first, table.n) {
		if row.state < stateProbe || row.macSize != 6 || !slices.Contains(macs, strings.ToUpper(hex.EncodeToString(row.mac[:6]))) {
			continue
		}
		switch row.family {
		case windows.AF_INET:
			found = append(found, netip.AddrFrom4(row.v4))
		case windows.AF_INET6:
			found = append(found, netip.AddrFrom16(row.v6))
		}
	}
	return found
}
