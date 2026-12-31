package es

import (
	"slices"

	"github.com/diurnel/foundation/ddd"
)

// Policy says after which saved event the state of an aggregate is worth a
// snapshot, for the handler that [NewSnapshotter] returns. Its field is
// unexported, so only [EveryEvents], [OnTerminal] and [AnyPolicy] build one
// that works. The zero Policy is what those constructors return for an
// argument that cannot work, and NewSnapshotter refuses it with
// [ErrIncompleteSnapshotter]; the compiler cannot refuse such an argument,
// since an int below 1, a nil function and an empty list are values of
// their types.
type Policy[E ddd.EventNamer] struct {
	satisfied func(ddd.Event[E]) bool
}

// EveryEvents returns the Policy satisfied by an event whose metadata holds
// under [StreamVersionKey] an int that is a multiple of n: the event that
// [Repository.Save] returns holds one. An event whose metadata holds no
// int under that key does not satisfy it. An n below 1 returns the zero
// Policy.
func EveryEvents[E ddd.EventNamer](n int) Policy[E] {
	if n < 1 {
		return Policy[E]{}
	}

	return Policy[E]{satisfied: func(event ddd.Event[E]) bool {
		metadata := event.Metadata()
		version, ok := metadata.Get(StreamVersionKey).(int)

		return ok && version%n == 0
	}}
}

// OnTerminal returns the Policy satisfied by an event whose payload makes
// terminal return true, such as the fact that closes the life of an
// aggregate. A nil terminal returns the zero Policy.
//
// A stream that ended receives no new event, so after a new Version is
// given to [NewSnapshots] OnTerminal writes no snapshot for it and every
// Load replays it whole.
func OnTerminal[E ddd.EventNamer](terminal func(E) bool) Policy[E] {
	if terminal == nil {
		return Policy[E]{}
	}

	return Policy[E]{satisfied: func(event ddd.Event[E]) bool {
		return terminal(event.Payload())
	}}
}

// AnyPolicy returns the Policy satisfied by an event that satisfies one of
// policies. No policy, or the zero Policy among them, returns the zero
// Policy. The given slice is copied.
func AnyPolicy[E ddd.EventNamer](policies ...Policy[E]) Policy[E] {
	if len(policies) == 0 || slices.ContainsFunc(policies, Policy[E].isZero) {
		return Policy[E]{}
	}

	list := policyList[E](slices.Clone(policies))

	return Policy[E]{satisfied: list.satisfiedBy}
}

// isZero reports whether p is the zero Policy.
func (p Policy[E]) isZero() bool {
	return p.satisfied == nil
}

// satisfiedBy reports whether event satisfies p. The zero Policy and a nil
// event, a typed nil included, satisfy nothing.
func (p Policy[E]) satisfiedBy(event ddd.Event[E]) bool {
	if p.satisfied == nil || isNil(event) {
		return false
	}

	return p.satisfied(event)
}

// policyList is the policies of an [AnyPolicy].
type policyList[E ddd.EventNamer] []Policy[E]

// satisfiedBy reports whether event satisfies one of l.
func (l policyList[E]) satisfiedBy(event ddd.Event[E]) bool {
	return slices.ContainsFunc(l, func(p Policy[E]) bool { return p.satisfiedBy(event) })
}
