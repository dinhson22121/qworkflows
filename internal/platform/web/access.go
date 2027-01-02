package web

import "context"

type Access struct {
	Remote     bool
	DeviceID   string
	DeviceName string
	ViewOnly   bool
}

type accessContextKey struct{}

func WithAccess(ctx context.Context, access Access) context.Context {
	return context.WithValue(ctx, accessContextKey{}, access)
}

func AccessFrom(ctx context.Context) Access {
	access, _ := ctx.Value(accessContextKey{}).(Access)
	return access
}

type devicesNavKey struct{}

func WithDevicesNav(ctx context.Context) context.Context {
	return context.WithValue(ctx, devicesNavKey{}, true)
}

func DevicesNavFrom(ctx context.Context) bool {
	on, _ := ctx.Value(devicesNavKey{}).(bool)
	return on
}
