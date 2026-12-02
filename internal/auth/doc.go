// Package auth owns login, logout, "who am I", sessions and password checks.
//
//   - Login checks username + password (bcrypt) and creates a session.
//     The session token goes to the browser in an HttpOnly cookie.
//     Only the SHA-256 hash of the token is stored in the sessions table.
//   - Failed logins are rate-limited per username (5 per minute).
//   - CreateAdmin makes the first admin (used by `create-admin` on the command line).
//   - CheckPassword is used later when an operator confirms a submit.
//
// auth reads the users table but does not manage users. The users package does that.
package auth
