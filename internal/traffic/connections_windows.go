package traffic

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tableOwnerPIDConnections = 4
	maxTableAttempts         = 5
)

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

type tcpRow4 struct {
	State, LocalAddress, LocalPort uint32
	RemoteAddress                  [4]byte
	RemotePort, PID                uint32
}

type tcpRow6 struct {
	LocalAddress            [16]byte
	LocalScope, LocalPort   uint32
	RemoteAddress           [16]byte
	RemoteScope, RemotePort uint32
	State, PID              uint32
}

func connections() map[uint32]int {
	out := map[uint32]int{}
	count := func(remote netip.Addr, pid uint32) {
		if !remote.IsUnspecified() && !remote.Unmap().IsLoopback() {
			out[pid]++
		}
	}
	for _, r := range tcpTable[tcpRow4](windows.AF_INET) {
		count(netip.AddrFrom4(r.RemoteAddress), r.PID)
	}
	for _, r := range tcpTable[tcpRow6](windows.AF_INET6) {
		count(netip.AddrFrom16(r.RemoteAddress), r.PID)
	}
	return out
}

func tcpTable[Row any](family uintptr) []Row {
	size := uint32(64 << 10)
	for range maxTableAttempts {
		buffer := make([]uint32, size/4+1)
		size = uint32(len(buffer) * 4)
		code, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, family, tableOwnerPIDConnections, 0)
		switch windows.Errno(code) {
		case 0:
			var row Row
			count := min(int(buffer[0]), (len(buffer)-1)*4/int(unsafe.Sizeof(row)))
			if count == 0 {
				return nil
			}
			return append([]Row(nil), unsafe.Slice((*Row)(unsafe.Pointer(&buffer[1])), count)...)
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 16 << 10
		default:
			return nil
		}
	}
	return nil
}
