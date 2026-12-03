package main

import (
	"context"

	"golang.org/x/sync/errgroup"
)

func goodErrgroup(ctx context.Context) error {
	g, gCtx := errgroup.WithContext(ctx)
	_ = gCtx
	g.Go(func() error {
		return nil
	})
	return g.Wait()
}
