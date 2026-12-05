// Package flags is a feature flag engine: flags are defined in code with a
// resolver, evaluated per scope (a user, a team, anything with a key), and
// the resolved value is persisted in a Store so it stays stable until
// changed.
//
// The root package depends only on the standard library. Persistent stores
// live in subpackages (flags/nock) and test helpers in flags/flagstest.
package flags
