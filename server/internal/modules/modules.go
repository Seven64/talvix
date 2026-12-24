// Package modules bündelt alle Fachmodule.
package modules

import (
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/logistics"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/material"
	"github.com/talvix/server/internal/modules/orders"
	"github.com/talvix/server/internal/modules/users"
	"github.com/talvix/server/internal/txn"
)

// Registry liefert alle Transaktionen und Wertehilfen.
func Registry(cfg config.Config) *txn.Registry {
	r := txn.NewRegistry()
	master.Register(r)
	material.Register(r)
	orders.Register(r)
	logistics.Register(r)
	finance.Register(r)
	users.Register(r, cfg)
	return r
}
