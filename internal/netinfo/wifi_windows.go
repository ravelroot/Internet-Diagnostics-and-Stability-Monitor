package netinfo

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"sismo/internal/model"
)

const (
	wlanClientVersion  = 2
	wlanConnected      = 1
	opcodeConnection   = 7
	opcodeChannel      = 8
	bssInfrastructure  = 1
	maxNameLength      = 256
	kilobitsPerMegabit = 1000
)

var (
	wlanapi                = windows.NewLazySystemDLL("wlanapi.dll")
	procWlanOpenHandle     = wlanapi.NewProc("WlanOpenHandle")
	procWlanCloseHandle    = wlanapi.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces = wlanapi.NewProc("WlanEnumInterfaces")
	procWlanQueryInterface = wlanapi.NewProc("WlanQueryInterface")
	procWlanFreeMemory     = wlanapi.NewProc("WlanFreeMemory")
	procWlanGetBSSList     = wlanapi.NewProc("WlanGetNetworkBssList")
)

type wlanInterface struct {
	GUID        windows.GUID
	Description [maxNameLength]uint16
	State       uint32
}

type wlanSSID struct {
	Length uint32
	Name   [32]byte
}

type wlanConnection struct {
	State           uint32
	Mode            uint32
	Profile         [maxNameLength]uint16
	SSID            wlanSSID
	BSSType         uint32
	BSSID           [6]byte
	PhyType         uint32
	PhyIndex        uint32
	SignalQuality   uint32
	RxRate          uint32
	TxRate          uint32
	SecurityEnabled uint32
	OneXEnabled     uint32
	Authentication  uint32
	Cipher          uint32
}

type wlanBSS struct {
	SSID            wlanSSID
	PhyID           uint32
	BSSID           [6]byte
	BSSType         uint32
	PhyType         uint32
	RSSI            int32
	LinkQuality     uint32
	InRegDomain     uint8
	BeaconPeriod    uint16
	Timestamp       uint64
	HostTimestamp   uint64
	Capabilities    uint16
	CenterFrequency uint32
	RateSetLength   uint32
	RateSet         [126]uint16
	IEOffset        uint32
	IESize          uint32
}

func currentWiFi() *model.WiFi {
	if wlanapi.Load() != nil {
		return nil
	}
	var version uint32
	var client uintptr
	if code, _, _ := procWlanOpenHandle.Call(wlanClientVersion, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&client))); code != 0 {
		return nil
	}
	defer procWlanCloseHandle.Call(client, 0)
	var list *struct {
		Count, Index uint32
		First        wlanInterface
	}
	if code, _, _ := procWlanEnumInterfaces.Call(client, 0, uintptr(unsafe.Pointer(&list))); code != 0 || list == nil {
		return nil
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	for _, item := range unsafe.Slice(&list.First, list.Count) {
		if item.State != wlanConnected {
			continue
		}
		if w := queryWiFi(client, item.GUID); w != nil {
			return w
		}
	}
	return nil
}

func queryWiFi(client uintptr, guid windows.GUID) *model.WiFi {
	query := func(opcode uintptr, out unsafe.Pointer) bool {
		var size uint32
		code, _, _ := procWlanQueryInterface.Call(client, uintptr(unsafe.Pointer(&guid)), opcode, 0, uintptr(unsafe.Pointer(&size)), uintptr(out), 0)
		return code == 0
	}
	var connection *wlanConnection
	if !query(opcodeConnection, unsafe.Pointer(&connection)) || connection == nil {
		return nil
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(connection)))
	w := &model.WiFi{
		SSID:     string(connection.SSID.Name[:min(connection.SSID.Length, uint32(len(connection.SSID.Name)))]),
		Signal:   int(connection.SignalQuality),
		Standard: wifiStandards[connection.PhyType],
		RxMbps:   float64(connection.RxRate) / kilobitsPerMegabit,
		TxMbps:   float64(connection.TxRate) / kilobitsPerMegabit,
	}
	var channel *uint32
	if query(opcodeChannel, unsafe.Pointer(&channel)) && channel != nil {
		w.Channel = int(*channel)
		procWlanFreeMemory.Call(uintptr(unsafe.Pointer(channel)))
	}
	w.Band = band(frequency(client, guid, connection), w.Channel)
	return w
}

func frequency(client uintptr, guid windows.GUID, connection *wlanConnection) uint32 {
	var list *struct {
		TotalSize, Count uint32
		First            wlanBSS
	}
	code, _, _ := procWlanGetBSSList.Call(client, uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&connection.SSID)), bssInfrastructure,
		uintptr(connection.SecurityEnabled), 0, uintptr(unsafe.Pointer(&list)))
	if code != 0 || list == nil {
		return 0
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	for _, b := range unsafe.Slice(&list.First, list.Count) {
		if b.BSSID == connection.BSSID {
			return b.CenterFrequency
		}
	}
	return 0
}
