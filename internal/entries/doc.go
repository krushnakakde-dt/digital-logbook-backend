// Package entries owns filled logsheets: open, save draft, submit, history,
// and the admin side: search, change log, reopen (reason required), void,
// and the Overview grid (machine × shift for a date, with setup warnings).
// Every write goes to entry_log.
//
// Rules:
//   - One live entry per logsheet + machine + date + shift (unique index).
//     "Open" returns the live entry if there is one, else creates a draft.
//   - An operator may only fill for machines they are allowed (plant + user_machines).
//   - Only a draft can change. Saves carry lock_version; a stale save is refused (409).
//   - The backend runs the engine as the final check. Submit needs the user's password,
//     fills signatures, and is refused while any issue remains.
//   - Every entry keeps the version it was filled on.
//   - Reopen: only a submitted entry; it goes back to draft and the operator sees the reason.
//   - Void: any entry that is not void; it frees the slot. Nothing is deleted.
//   - Overview: a slot is "missing" when its shift is over and it is not submitted.
//   - Dates and the current shift use the plant time zone.
package entries
