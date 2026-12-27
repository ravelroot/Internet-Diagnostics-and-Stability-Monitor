package traffic

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	sessionName          = "SismoNetworkTrace"
	traceRealTime        = 0x100
	processRealTime      = 0x100
	processEventRecord   = 0x10000000
	nodeTracedGUID       = 0x20000
	clockSystemTime      = 2
	controlStop          = 1
	enableProvider       = 1
	levelInformation     = 4
	keywordIPv4          = 0x10
	keywordIPv6          = 0x20
	invalidTrace         = ^uint64(0)
	errorAlreadyExists   = 183
	errorCtxClosePending = 7007
	bufferSizeKB         = 256
	stopTimeout          = 3 * time.Second
)

var (
	advapi32           = windows.NewLazySystemDLL("advapi32.dll")
	procStartTrace     = advapi32.NewProc("StartTraceW")
	procControlTrace   = advapi32.NewProc("ControlTraceW")
	procEnableTraceEx2 = advapi32.NewProc("EnableTraceEx2")
	procOpenTrace      = advapi32.NewProc("OpenTraceW")
	procProcessTrace   = advapi32.NewProc("ProcessTrace")
	procCloseTrace     = advapi32.NewProc("CloseTrace")

	kernelNetwork = windows.GUID{Data1: 0x7dd42a49, Data2: 0x5329, Data3: 0x4832, Data4: [8]byte{0x8d, 0xfd, 0x43, 0xd9, 0x79, 0x15, 0x3a, 0x88}}
	sessionGUID   = windows.GUID{Data1: 0x5b1c9a7e, Data2: 0x3f0d, Data3: 0x4c52, Data4: [8]byte{0x9e, 0x41, 0x6a, 0x0f, 0x2d, 0x8b, 0x77, 0x10}}

	activeTrace  atomic.Pointer[etwCounter]
	onTraceEvent = sync.OnceValue(func() uintptr { return windows.NewCallback(handleTraceEvent) })
)

type nodeHeader struct {
	BufferSize        uint32
	ProviderID        uint32
	HistoricalContext uint64
	TimeStamp         int64
	GUID              windows.GUID
	ClientContext     uint32
	Flags             uint32
}

type traceProperties struct {
	Node                nodeHeader
	BufferSize          uint32
	MinimumBuffers      uint32
	MaximumBuffers      uint32
	MaximumFileSize     uint32
	LogFileMode         uint32
	FlushTimer          uint32
	EnableFlags         uint32
	AgeLimit            int32
	NumberOfBuffers     uint32
	FreeBuffers         uint32
	EventsLost          uint32
	BuffersWritten      uint32
	LogBuffersLost      uint32
	RealTimeBuffersLost uint32
	LoggerThreadID      uintptr
	LogFileNameOffset   uint32
	LoggerNameOffset    uint32
	name                [64]uint16
}

type traceLogfile struct {
	LogFileName      *uint16
	LoggerName       *uint16
	CurrentTime      int64
	BuffersRead      uint32
	ProcessTraceMode uint32
	CurrentEvent     [88]byte
	LogfileHeader    [280]byte
	BufferCallback   uintptr
	BufferSize       uint32
	Filled           uint32
	EventsLost       uint32
	EventCallback    uintptr
	IsKernelTrace    uint32
	Context          uintptr
}

type eventRecord struct {
	Size              uint16
	HeaderType        uint16
	Flags             uint16
	EventProperty     uint16
	ThreadID          uint32
	ProcessID         uint32
	TimeStamp         int64
	ProviderID        windows.GUID
	ID                uint16
	Version           uint8
	Channel           uint8
	Level             uint8
	Opcode            uint8
	Task              uint16
	Keyword           uint64
	ProcessorTime     uint64
	ActivityID        windows.GUID
	BufferContext     uint32
	ExtendedDataCount uint16
	UserDataLength    uint16
	ExtendedData      uintptr
	UserData          unsafe.Pointer
	UserContext       uintptr
}

type etwCounter struct {
	mutex   sync.Mutex
	byPID   map[uint32]*counters
	session uint64
	trace   uint64
	done    chan struct{}
	own     uint32
}

func newProperties() *traceProperties {
	p := &traceProperties{BufferSize: bufferSizeKB, MinimumBuffers: 8, MaximumBuffers: 64, LogFileMode: traceRealTime, FlushTimer: 1}
	p.Node = nodeHeader{BufferSize: uint32(unsafe.Sizeof(*p)), GUID: sessionGUID, ClientContext: clockSystemTime, Flags: nodeTracedGUID}
	p.LoggerNameOffset = uint32(unsafe.Offsetof(p.name))
	return p
}

func status(code uintptr) error {
	if code == 0 {
		return nil
	}
	return windows.Errno(code)
}

func stopSession(handle uint64) error {
	name, err := windows.UTF16PtrFromString(sessionName)
	if err != nil {
		return err
	}
	code, _, _ := procControlTrace.Call(uintptr(handle), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(newProperties())), controlStop)
	return status(code)
}

func startCounter() (*etwCounter, error) {
	name, err := windows.UTF16PtrFromString(sessionName)
	if err != nil {
		return nil, err
	}
	c := &etwCounter{byPID: map[uint32]*counters{}, done: make(chan struct{}), own: uint32(os.Getpid())}
	start := func() error {
		code, _, _ := procStartTrace.Call(uintptr(unsafe.Pointer(&c.session)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(newProperties())))
		return status(code)
	}
	err = start()
	if errors.Is(err, windows.Errno(errorAlreadyExists)) {
		if err = stopSession(0); err == nil {
			err = start()
		}
	}
	if err != nil {
		return nil, fmt.Errorf("iniciar a leitura de rede do Windows: %w", err)
	}
	code, _, _ := procEnableTraceEx2.Call(uintptr(c.session), uintptr(unsafe.Pointer(&kernelNetwork)), enableProvider, levelInformation, keywordIPv4|keywordIPv6, 0, 0, 0)
	if err := status(code); err != nil {
		return nil, errors.Join(fmt.Errorf("ativar o provedor de rede: %w", err), stopSession(c.session))
	}
	activeTrace.Store(c)
	logfile := &traceLogfile{LoggerName: name, ProcessTraceMode: processRealTime | processEventRecord, EventCallback: onTraceEvent()}
	handle, _, openErr := procOpenTrace.Call(uintptr(unsafe.Pointer(logfile)))
	c.trace = uint64(handle)
	if c.trace == invalidTrace {
		activeTrace.Store(nil)
		return nil, errors.Join(fmt.Errorf("abrir a leitura de rede: %w", openErr), stopSession(c.session))
	}
	go func() {
		defer close(c.done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = procProcessTrace.Call(uintptr(unsafe.Pointer(&c.trace)), 1, 0, 0)
	}()
	return c, nil
}

func handleTraceEvent(record *eventRecord) uintptr {
	c := activeTrace.Load()
	if c == nil || record == nil || record.UserData == nil || record.ProviderID != kernelNetwork {
		return 0
	}
	event, ok := decode(record.ID, unsafe.Slice((*byte)(record.UserData), record.UserDataLength))
	if !ok || event.pid == c.own {
		return 0
	}
	local, ignore := classify(event.addresses[0], event.addresses[1])
	if ignore {
		return 0
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	total := c.byPID[event.pid]
	if total == nil {
		total = &counters{}
		c.byPID[event.pid] = total
	}
	total.add(event.kind, int64(event.size), local)
	return 0
}

func (c *etwCounter) take() map[uint32]*counters {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	out := c.byPID
	c.byPID = make(map[uint32]*counters, len(out))
	return out
}

func (c *etwCounter) close() error {
	activeTrace.CompareAndSwap(c, nil)
	err := stopSession(c.session)
	code, _, _ := procCloseTrace.Call(uintptr(c.trace))
	if code != errorCtxClosePending {
		err = errors.Join(err, status(code))
	}
	select {
	case <-c.done:
	case <-time.After(stopTimeout):
		err = errors.Join(err, errors.New("a leitura de rede demorou para encerrar"))
	}
	return err
}
