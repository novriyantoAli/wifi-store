package testutil

import "context"

// PassthroughTransactor runs a unit-of-work function without a real transaction,
// so service tests can assert repository calls without a database. It is the
// shared test double for db.Transactor.
type PassthroughTransactor struct{}

func (PassthroughTransactor) Transaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
