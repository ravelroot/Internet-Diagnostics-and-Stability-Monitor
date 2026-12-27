package traffic

import (
	"testing"
	"unsafe"
)

func TestWindowsStructureLayout(t *testing.T) {
	var p traceProperties
	var l traceLogfile
	var e eventRecord
	cases := map[string][2]uintptr{
		"EVENT_TRACE_PROPERTIES":       {unsafe.Offsetof(p.name), 120},
		"WNODE_HEADER.Guid":            {unsafe.Offsetof(p.Node.GUID), 24},
		"LoggerThreadId":               {unsafe.Offsetof(p.LoggerThreadID), 104},
		"LoggerNameOffset":             {unsafe.Offsetof(p.LoggerNameOffset), 116},
		"EVENT_TRACE_LOGFILEW":         {unsafe.Sizeof(l), 448},
		"EventRecordCallback":          {unsafe.Offsetof(l.EventCallback), 424},
		"ProcessTraceMode":             {unsafe.Offsetof(l.ProcessTraceMode), 28},
		"EVENT_RECORD":                 {unsafe.Sizeof(e), 112},
		"EVENT_RECORD.UserData":        {unsafe.Offsetof(e.UserData), 96},
		"EVENT_RECORD.UserDataLength":  {unsafe.Offsetof(e.UserDataLength), 86},
		"EVENT_RECORD.EventDescriptor": {unsafe.Offsetof(e.ID), 40},
		"MIB_TCPROW_OWNER_PID":         {unsafe.Sizeof(tcpRow4{}), 24},
		"MIB_TCP6ROW_OWNER_PID":        {unsafe.Sizeof(tcpRow6{}), 56},
	}
	for name, c := range cases {
		if c[0] != c[1] {
			t.Errorf("%s: %d, esperava %d", name, c[0], c[1])
		}
	}
}

func TestIdentifierKnowsTheSystem(t *testing.T) {
	if a := newIdentifier().app(systemPID); a.Key != "system" {
		t.Fatalf("%+v", a)
	}
}

func TestConnectionTableDoesNotFail(t *testing.T) {
	connections()
}
