//go:build !windows

package probe

import "errors"

func NewPinger() (Pinger, error) {
	return nil, errors.New("o teste ICMP só está disponível no Windows")
}
