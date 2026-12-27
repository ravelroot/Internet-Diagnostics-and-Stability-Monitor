package netinfo

import (
	"errors"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"

	"sismo/internal/model"
)

const (
	flagDHCP        = 0x4
	mibIfNormal     = 0
	unknownSpeed    = ^uint64(0)
	adapterFlags    = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	initialListSize = 32 << 10
)

type system struct{}

func New() Source { return system{} }

func (system) Adapter() (model.Adapter, error) {
	var index uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Port: 443, Addr: [4]byte{1, 1, 1, 1}}, &index); err != nil {
		return model.Adapter{}, errors.Join(ErrOffline, err)
	}
	list, err := adapters()
	if err != nil {
		return model.Adapter{}, err
	}
	for a := list; a != nil; a = a.Next {
		if a.IfIndex == index {
			return describe(a), nil
		}
	}
	return model.Adapter{}, ErrOffline
}

func adapters() (*windows.IpAdapterAddresses, error) {
	size := uint32(initialListSize)
	for {
		buffer := make([]uint64, size/8+1)
		size = uint32(len(buffer) * 8)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, adapterFlags, 0, first, &size)
		if err == nil {
			return first, nil
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return nil, err
		}
	}
}

func address(s windows.SocketAddress) (netip.Addr, bool) {
	a, ok := netip.AddrFromSlice(s.IP())
	return a.Unmap(), ok
}

func describe(a *windows.IpAdapterAddresses) model.Adapter {
	out := model.Adapter{
		Index:       int(a.IfIndex),
		Name:        windows.UTF16PtrToString(a.FriendlyName),
		Description: windows.UTF16PtrToString(a.Description),
		Kind:        adapterKind(a.IfType),
		DHCP:        a.Flags&flagDHCP != 0,
		DNS:         []string{},
	}
	if speed := min(a.TransmitLinkSpeed, a.ReceiveLinkSpeed); speed != unknownSpeed {
		out.LinkMbps = float64(speed) / 1e6
	}
	for u := a.FirstUnicastAddress; u != nil; u = u.Next {
		if ip, ok := address(u.Address); ok && ip.Is4() {
			out.Address = ip.String()
			break
		}
	}
	for g := a.FirstGatewayAddress; g != nil; g = g.Next {
		if ip, ok := address(g.Address); ok && ip.Is4() {
			out.Gateway = ip.String()
			break
		}
	}
	for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
		if ip, ok := address(d.Address); ok && (ip.Is4() || ip.IsGlobalUnicast()) {
			out.DNS = append(out.DNS, ip.String())
		}
	}
	if out.Kind == model.AdapterWiFi {
		out.WiFi = currentWiFi()
	}
	return out
}

func (system) Counters(index int) (uint64, uint64, error) {
	row := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	if err := windows.GetIfEntry2Ex(mibIfNormal, &row); err != nil {
		return 0, 0, err
	}
	return row.InOctets, row.OutOctets, nil
}

func (system) Signal() int {
	if w := currentWiFi(); w != nil {
		return w.Signal
	}
	return 0
}
