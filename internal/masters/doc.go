// Package masters is the API over master data: plants, machines, shifts,
// employees, and generic lists (master_lists / master_items).
//
// Master data is entered in pgAdmin or with seed SQL, so this API is read-only.
// Shifts are fixed at 3 per plant for now (seed SQL).
//
// Operators only see their own plant. For machines they only see the ones
// they are allowed to fill (no user_machines rows = all machines of their plant).
package masters
