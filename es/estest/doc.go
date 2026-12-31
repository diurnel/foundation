// Package estest holds the test doubles of es that other packages use when
// they test against it: [NewEventStore], a store of streams in memory,
// [NewSnapshotStore], a store of snapshots in memory, and [NewRepository],
// a repository over such a store for the tests of a slice, which fails the
// test when a handler applied a fact to an aggregate and did not save it.
// It checks one fact per command, which follows from the command-handler
// rule of ddd; [NewRepository] states what that means for a handler.
package estest
