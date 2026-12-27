//go:build !windows

package remedy

import "errors"

func NewShell() (Shell, error) {
	return nil, errors.New("as correções só estão disponíveis no Windows")
}
