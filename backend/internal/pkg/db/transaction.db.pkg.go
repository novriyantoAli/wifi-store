package database

import (
	"context"

	"gorm.io/gorm"
)

// Transactor runs a function inside one database transaction.
//
// Repositories keep their existing signatures: they call Database.WithContext,
// which joins the transaction carried by the context. That makes a use case that
// writes across several repositories atomic without a transaction parameter
// leaking into every repository method.
type Transactor interface {
	Transaction(ctx context.Context, fn func(ctx context.Context) error) error
}

type transactionKey struct{}

// Transaction begins a transaction when the context does not already carry one and
// runs fn with a context that does. Nested calls join the outer transaction instead
// of opening a second one, so helpers can be composed safely.
//
// Returning an error rolls the whole transaction back; returning nil commits it.
func (d *Database) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := transactionFrom(ctx); ok {
		return fn(ctx)
	}

	return d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, transactionKey{}, tx))
	})
}

// WithContext returns a session bound to ctx and, when the caller is inside a
// Transaction, to that transaction. It shadows the embedded *gorm.DB method on
// purpose: this is the single place where repository work joins a transaction.
func (d *Database) WithContext(ctx context.Context) *gorm.DB {
	if ctx == nil {
		ctx = context.Background()
	}
	if tx, ok := transactionFrom(ctx); ok {
		return tx.WithContext(ctx)
	}
	return d.DB.WithContext(ctx)
}

func transactionFrom(ctx context.Context) (*gorm.DB, bool) {
	if ctx == nil {
		return nil, false
	}
	tx, ok := ctx.Value(transactionKey{}).(*gorm.DB)
	return tx, ok
}
