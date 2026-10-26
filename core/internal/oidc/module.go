package oidc

import "context"

type moduleKey struct{}

// WithModule marks ctx as a request that reached the core over the back
// channel of module id (package backchannel): the socket it came in on
// names the module, nothing the module sends does. Client checks then
// accept only that module's client, and discovery names the endpoints
// under manifest.CoreURL.
func WithModule(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, moduleKey{}, id)
}

// ModuleFrom returns the module of a back channel request; ok is false
// for every other request.
func ModuleFrom(ctx context.Context) (id string, ok bool) {
	id, ok = ctx.Value(moduleKey{}).(string)
	return id, ok
}
