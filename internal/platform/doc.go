// Package platform groups shared plumbing with no business rules:
// config, db (pool, InTx, migrations), httpx (JSON + error mapping),
// apperr (typed errors), middleware (session, roles, CSRF, logging, recovery)
// and dbtest (test database helper).
package platform
