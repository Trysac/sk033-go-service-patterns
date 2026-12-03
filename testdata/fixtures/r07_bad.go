package main

import "golang.org/x/sync/errgroup"

func badErrgroup() error {
	var g errgroup.Group
	g.Go(func() error {
		return nil
	})
	return g.Wait()
}
