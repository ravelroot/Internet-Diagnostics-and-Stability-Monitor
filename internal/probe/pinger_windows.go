package probe

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ipSuccess         = 0
	ipTTLExpired      = 11013
	errRequestTimeout = windows.Errno(11010)
	payloadSize       = 32
	replySize         = 40 + payloadSize + 8 + 64
	clockSlack        = 1.5
)

var (
	iphlpapi              = windows.NewLazySystemDLL("iphlpapi.dll")
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procIcmpCreateFile    = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle   = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho      = iphlpapi.NewProc("IcmpSendEcho")
	procQueryCounter      = kernel32.NewProc("QueryPerformanceCounter")
	procQueryFrequency    = kernel32.NewProc("QueryPerformanceFrequency")
	performanceFrequency  = queryCounter(procQueryFrequency)
	payload               = [payloadSize]byte{'s', 'i', 's', 'm', 'o'}
	invalidIcmpFileHandle = ^uintptr(0)
)

type ipOptions struct {
	TTL         uint8
	TOS         uint8
	Flags       uint8
	OptionsSize uint8
	OptionsData uintptr
}

type echoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptions
}

type icmpPinger struct{}

func NewPinger() (Pinger, error) {
	handle, err := openIcmp()
	if err != nil {
		return nil, err
	}
	_, _, _ = procIcmpCloseHandle.Call(handle)
	return icmpPinger{}, nil
}

func openIcmp() (uintptr, error) {
	handle, _, err := procIcmpCreateFile.Call()
	if handle == invalidIcmpFileHandle || handle == 0 {
		return 0, fmt.Errorf("abrir ICMP: %w", err)
	}
	return handle, nil
}

func queryCounter(proc *windows.LazyProc) int64 {
	var v int64
	_, _, _ = proc.Call(uintptr(unsafe.Pointer(&v)))
	return v
}

func (icmpPinger) Ping(ctx context.Context, address netip.Addr, ttl int, timeout time.Duration) (Reply, error) {
	if err := ctx.Err(); err != nil {
		return Reply{}, err
	}
	if !address.Is4() {
		return Reply{}, fmt.Errorf("endereço %s não é IPv4", address)
	}
	if ttl <= 0 {
		ttl = 128
	}
	handle, err := openIcmp()
	if err != nil {
		return Reply{}, err
	}
	defer procIcmpCloseHandle.Call(handle)
	octets := address.As4()
	options := ipOptions{TTL: uint8(ttl)}
	buffer := make([]byte, replySize)
	runtime.LockOSThread()
	started := queryCounter(procQueryCounter)
	count, _, err := procIcmpSendEcho.Call(
		handle,
		uintptr(binary.LittleEndian.Uint32(octets[:])),
		uintptr(unsafe.Pointer(&payload[0])),
		payloadSize,
		uintptr(unsafe.Pointer(&options)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		uintptr(timeout.Milliseconds()),
	)
	elapsed := queryCounter(procQueryCounter) - started
	runtime.UnlockOSThread()
	if count == 0 {
		if err == errRequestTimeout {
			return Reply{}, ErrTimeout
		}
		return Reply{}, fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	raw := (*echoReply)(unsafe.Pointer(&buffer[0]))
	var from [4]byte
	binary.LittleEndian.PutUint32(from[:], raw.Address)
	reply := Reply{From: netip.AddrFrom4(from), RTT: refine(raw.RoundTripTime, elapsed), Expired: raw.Status == ipTTLExpired}
	if raw.Status != ipSuccess && raw.Status != ipTTLExpired {
		return reply, ErrTimeout
	}
	return reply, nil
}

func refine(reported uint32, ticks int64) time.Duration {
	coarse := time.Duration(reported) * time.Millisecond
	if performanceFrequency <= 0 {
		return coarse
	}
	measured := time.Duration(float64(ticks) / float64(performanceFrequency) * float64(time.Second))
	if diff := Milliseconds(measured - coarse); diff < 0 || diff > clockSlack {
		return coarse
	}
	return measured
}
