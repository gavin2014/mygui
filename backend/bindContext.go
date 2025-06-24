package backend

import "context"

type BindContexts interface {
	BindContext(ctx context.Context)
}
