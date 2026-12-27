package netinfo

import (
	"errors"

	"sismo/internal/model"
)

var ErrOffline = errors.New("nenhuma conexão de rede ativa")

type Source interface {
	Adapter() (model.Adapter, error)
	Counters(index int) (received, sent uint64, err error)
	Signal() int
}

var wifiStandards = map[uint32]string{
	4: "802.11a", 5: "802.11b", 6: "802.11g", 7: "Wi-Fi 4", 8: "Wi-Fi 5", 9: "WiGig", 10: "Wi-Fi 6", 11: "Wi-Fi 7",
}

func band(frequencyKHz uint32, channel int) string {
	mhz := frequencyKHz / 1000
	switch {
	case mhz >= 5925:
		return "6 GHz"
	case mhz >= 5000:
		return "5 GHz"
	case mhz >= 2400:
		return "2,4 GHz"
	case channel > 14:
		return "5 GHz"
	case channel > 0:
		return "2,4 GHz"
	default:
		return ""
	}
}

const (
	interfaceEthernet = 6
	interfacePPP      = 23
	interfaceWiFi     = 71
	interfaceTunnel   = 131
	interfaceWWAN     = 243
	interfaceWWAN2    = 244
	interfaceVirtual  = 53
)

func adapterKind(kind uint32) string {
	switch kind {
	case interfaceEthernet:
		return model.AdapterEthernet
	case interfaceWiFi:
		return model.AdapterWiFi
	case interfaceWWAN, interfaceWWAN2:
		return model.AdapterMobile
	case interfacePPP, interfaceTunnel, interfaceVirtual:
		return model.AdapterVPN
	default:
		return model.AdapterOther
	}
}
