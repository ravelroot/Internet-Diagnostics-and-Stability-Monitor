package netinfo

import (
	"testing"
	"unsafe"
)

func TestWiFiStructureLayout(t *testing.T) {
	var c wlanConnection
	var b wlanBSS
	cases := map[string][2]uintptr{
		"WLAN_INTERFACE_INFO":        {unsafe.Sizeof(wlanInterface{}), 532},
		"WLAN_CONNECTION_ATTRIBUTES": {unsafe.Sizeof(c), 604},
		"dot11Ssid":                  {unsafe.Offsetof(c.SSID), 520},
		"dot11PhyType":               {unsafe.Offsetof(c.PhyType), 568},
		"wlanSignalQuality":          {unsafe.Offsetof(c.SignalQuality), 576},
		"ulRxRate":                   {unsafe.Offsetof(c.RxRate), 580},
		"WLAN_BSS_ENTRY":             {unsafe.Sizeof(b), 360},
		"ulChCenterFrequency":        {unsafe.Offsetof(b.CenterFrequency), 92},
	}
	for name, v := range cases {
		if v[0] != v[1] {
			t.Errorf("%s: %d, esperava %d", name, v[0], v[1])
		}
	}
}

func TestReadsDoNotPanic(t *testing.T) {
	source := New()
	if a, err := source.Adapter(); err == nil {
		if _, _, err := source.Counters(a.Index); err != nil {
			t.Logf("contadores: %v", err)
		}
		t.Logf("adaptador do tipo %s", a.Kind)
	} else {
		t.Logf("sem adaptador: %v", err)
	}
	source.Signal()
}
