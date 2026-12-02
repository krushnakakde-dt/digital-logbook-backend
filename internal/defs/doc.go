// Package defs owns logsheet definitions: logsheets, versions (revs), forms,
// fields, which machines use a logsheet, publish and new revision.
//
// Rules:
//   - Only a draft version can change. A published version is frozen.
//   - A logsheet has at most one draft and at most one published version.
//   - Publishing runs engine.CheckSchema; publishing a new rev retires the old one.
//   - A new revision starts as a copy of a chosen rev.
//   - Logsheets are deactivated, never deleted. Forms and fields can be removed
//     only while their version is a draft.
//   - Every change is written to def_log.
//
// Other packages read a published schema through Loader (see loader.go).
package defs
