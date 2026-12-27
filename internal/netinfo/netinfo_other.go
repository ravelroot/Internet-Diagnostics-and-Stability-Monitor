//go:build !windows

package netinfo

import "sismo/internal/model"

type system struct{}

func New() Source { return system{} }

func (system) Adapter() (model.Adapter, error) { return model.Adapter{}, ErrOffline }

func (system) Counters(int) (uint64, uint64, error) { return 0, 0, ErrOffline }

func (system) Signal() int { return 0 }
