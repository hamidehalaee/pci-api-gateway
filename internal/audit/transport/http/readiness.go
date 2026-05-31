package http

import "context"

type ReadinessFunc func(ctx context.Context) map[string]error

func (f ReadinessFunc) Ready(ctx context.Context) map[string]error {
	return f(ctx)
}
