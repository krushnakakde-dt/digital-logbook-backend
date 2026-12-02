// Package users is the admin side of user management: list, create, edit,
// deactivate, and reset password. It also sets role, plant, linked employee
// and allowed machines (user_machines).
//
// Rules:
//   - Users are never deleted; they are set inactive.
//   - An operator must have a plant. Allowed machines must be in that plant.
//     No allowed machines = all machines of the plant.
//   - A linked employee must be in the user's plant, and belongs to one user only.
//   - The admin cannot deactivate or demote themselves, and the last active admin stays.
//   - Deactivating a user, changing the role, or resetting the password ends their sessions.
//
// Password hashing and the username / password rules come from the auth package.
package users
