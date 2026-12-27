//go:build !windows

package traffic

import "errors"

func NewMeter() (Meter, error) {
	return nil, errors.New("a leitura por programa só está disponível no Windows")
}
