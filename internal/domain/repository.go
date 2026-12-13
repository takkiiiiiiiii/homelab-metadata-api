package domain

import (
	"context"
	"errors"
)

var (
	ErrInvalid     = errors.New("invalid request")
	ErrNetwork     = errors.New("invalid network configuration")
	ErrMissing     = errors.New("resource not found")
	ErrConflict    = errors.New("resource conflict")
	ErrUnavailable = errors.New("database unavailable")
)

type IPConflict struct{ Address string }

func (e IPConflict) Error() string { return "IP address is already allocated" }

type InstanceRepository interface {
	Instances(context.Context) ([]Instance, error)
	Instance(context.Context, string) (Instance, error)
	// Put validates the locked target network before writing the instance in the same transaction.
	Put(context.Context, Instance, func(Network) error) (bool, error)
	DeleteInstance(context.Context, string) error
}

type HypervisorRepository interface {
	Hypervisors(context.Context) ([]Hypervisor, error)
	Hypervisor(context.Context, uint64) (Hypervisor, error)
}

type NetworkRepository interface {
	Networks(context.Context) ([]Network, error)
	Network(context.Context, uint64) (Network, error)
	IPs(context.Context, uint64) ([]IP, error)
}

type SSHKeyRepository interface {
	Keys(context.Context) ([]SSHKey, error)
	Key(context.Context, uint64) (SSHKey, error)
	CreateKey(context.Context, string, string, string, [32]byte) (SSHKey, error)
	DeleteKey(context.Context, uint64) error
}
