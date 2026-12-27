package traffic

import (
	"encoding/binary"
	"net/netip"
)

const (
	eventTCPSend4       = 10
	eventTCPReceive4    = 11
	eventTCPRetransmit4 = 14
	eventTCPSend6       = 26
	eventTCPReceive6    = 27
	eventTCPRetransmit6 = 30
	eventUDPSend4       = 42
	eventUDPReceive4    = 43
	eventUDPSend6       = 58
	eventUDPReceive6    = 59
)

type packetEvent struct {
	pid       uint32
	size      uint32
	kind      direction
	addresses [2]netip.Addr
}

func decode(id uint16, data []byte) (packetEvent, bool) {
	var e packetEvent
	wide := false
	switch id {
	case eventTCPSend4, eventUDPSend4:
		e.kind = sent
	case eventTCPReceive4, eventUDPReceive4:
		e.kind = received
	case eventTCPRetransmit4:
		e.kind = retransmitted
	case eventTCPSend6, eventUDPSend6:
		e.kind, wide = sent, true
	case eventTCPReceive6, eventUDPReceive6:
		e.kind, wide = received, true
	case eventTCPRetransmit6:
		e.kind, wide = retransmitted, true
	default:
		return e, false
	}
	length := 4
	if wide {
		length = 16
	}
	if len(data) < 8+2*length {
		return e, false
	}
	e.pid = binary.LittleEndian.Uint32(data)
	e.size = binary.LittleEndian.Uint32(data[4:])
	for i := range e.addresses {
		e.addresses[i], _ = netip.AddrFromSlice(data[8+i*length : 8+(i+1)*length])
	}
	return e, true
}
