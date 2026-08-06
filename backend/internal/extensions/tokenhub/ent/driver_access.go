package ent

import "entgo.io/ent/dialect"

// Driver exposes the transaction-bound driver to the TokenHub composition
// layer. It is used to bind the core Ent client to the exact same SQL
// transaction for cross-boundary writes.
func (c *Client) Driver() dialect.Driver {
	return c.driver
}
