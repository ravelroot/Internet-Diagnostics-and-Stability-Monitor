package netinfo

import (
	"testing"

	"sismo/internal/model"
)

func TestBand(t *testing.T) {
	cases := []struct {
		khz     uint32
		channel int
		want    string
	}{{5_220_000, 44, "5 GHz"}, {2_437_000, 6, "2,4 GHz"}, {5_975_000, 5, "6 GHz"}, {0, 6, "2,4 GHz"}, {0, 149, "5 GHz"}, {0, 0, ""}}
	for _, c := range cases {
		if got := band(c.khz, c.channel); got != c.want {
			t.Errorf("%d kHz, canal %d: %q", c.khz, c.channel, got)
		}
	}
}

func TestAdapterKind(t *testing.T) {
	cases := map[uint32]string{6: model.AdapterEthernet, 71: model.AdapterWiFi, 243: model.AdapterMobile, 53: model.AdapterVPN, 1: model.AdapterOther}
	for in, want := range cases {
		if got := adapterKind(in); got != want {
			t.Errorf("tipo %d: %s", in, got)
		}
	}
}
