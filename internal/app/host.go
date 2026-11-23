package app

import (
	"context"
	"fmt"

	"github.com/uhiddename/reloc/internal/vpn"
)

func (a *App) ListHosts(ctx context.Context) ([]vpn.Host, error) {
	hosts, err := a.store.ListHosts(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: list hosts: %w", err)
	}
	return hosts, nil
}

func (a *App) GetHostByName(ctx context.Context, name string) (vpn.Host, error) {
	h, err := a.store.GetHostByName(ctx, name)
	if err != nil {
		return vpn.Host{}, fmt.Errorf("app: get host by name: %w", err)
	}
	return h, nil
}

func (a *App) CreateHost(ctx context.Context, h vpn.Host) (vpn.Host, error) {
	h, err := a.store.CreateHost(ctx, h)
	if err != nil {
		return vpn.Host{}, fmt.Errorf("app: create host: %w", err)
	}
	return h, nil
}
