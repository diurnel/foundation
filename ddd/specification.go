package ddd

import (
	"errors"
	"slices"
)

// Rule is a business rule applied to a candidate of type T. It returns nil
// when the candidate satisfies the rule, and the violation otherwise.
type Rule[T any] func(candidate T) error

// Specification composes rules that together decide whether a candidate of
// type T is valid. And, Unless and AndNot each return a new specification
// that holds the rules of the receiver followed by one more, and
// SatisfiedBy applies the rules to a candidate in the order they were
// added.
//
// A specification is built with one of two constructors, which differ in
// what SatisfiedBy reports:
//   - [NewSpecification] applies every rule and reports every violation:
//     several are joined with errors.Join, and one alone is reported as
//     it is.
//   - [NewFirstFailureSpecification] reports the first violation alone
//     and, while it carries one, calls no later rule added with And or
//     AndNot.
//
// In both, one violation alone is the violation itself and not a wrapper
// of it: it is the error the rule returned, or the violation given to
// AndNot, and compares equal to it with ==.
//
// The zero Specification is invalid, and so is a specification built or
// extended with a nil rule, or with a violation that is nil or holds a nil
// pointer: SatisfiedBy calls no rule and returns
// [ErrInvalidSpecification]. An invalid specification stays invalid
// whatever is added to it.
//
// A specification is immutable: And, Unless and AndNot leave the receiver
// unchanged, and SatisfiedBy only reads it. It is kept so for two reasons:
//   - A specification can be extended in several ways, each for its own
//     use, and no extension reaches another or the specification it came
//     from.
//   - One specification can be used from many goroutines, to build on or
//     to evaluate, with no rule about when it is built and no lock.
//
// The cost is that the specification returned by And, Unless and AndNot
// must be used, as the slice returned by append must: a call whose result
// is discarded adds nothing. A copy made by value is independent of the
// original in the same way.
type Specification[T any] struct {
	steps        steps[T]
	firstFailure bool
	invalid      bool
}

// NewSpecification returns a specification that applies every rule and
// reports every violation at once. Several violations are joined with
// errors.Join. One violation alone is returned as it is, with no wrapper:
// it is the error the rule returned, or the violation given to AndNot, and
// compares equal to it with ==. It suits the validation of input, where
// the caller wants to see every problem of a candidate.
//
// A nil rule makes the specification invalid.
func NewSpecification[T any](rule Rule[T]) *Specification[T] {
	return newSpecification(rule, false)
}

// NewFirstFailureSpecification returns a specification that reports the
// first violation alone: once a rule fails, no later rule added with And
// or AndNot is called. The violation is returned as it is, with no
// wrapper: it is the error the rule returned, or the violation given to
// AndNot, and compares equal to it with ==. It suits rules that are costly
// to apply, and callers that need one violation only.
//
// A nil rule makes the specification invalid.
func NewFirstFailureSpecification[T any](rule Rule[T]) *Specification[T] {
	return newSpecification(rule, true)
}

// newSpecification returns a specification whose first step is rule, added
// as And adds one.
func newSpecification[T any](rule Rule[T], firstFailure bool) *Specification[T] {
	first := step[T]{kind: stepAnd, rule: rule}

	return &Specification[T]{
		steps:        steps[T]{}.with(first),
		firstFailure: firstFailure,
		invalid:      !first.valid(),
	}
}

// And returns a new specification that adds a rule the candidate must
// satisfy, and leaves the receiver unchanged. A specification built with
// [NewSpecification] joins the rule's violation to the ones accumulated so
// far; one built with [NewFirstFailureSpecification] does not call the
// rule while it carries a violation.
//
// A nil rule makes the specification invalid. And on a nil specification
// returns a new, invalid one.
func (s *Specification[T]) And(rule Rule[T]) *Specification[T] {
	return s.extended(step[T]{kind: stepAnd, rule: rule})
}

// Unless returns a new specification that adds a rule that pardons the
// candidate, and leaves the receiver unchanged. The rule matters only when
// earlier rules failed: when it passes the candidate, every violation
// accumulated so far is discarded; when it fails too, the accumulated
// violations are kept and its own is discarded. When nothing has failed,
// the rule is not called.
//
// Unless is not a boolean disjunction between two neighbouring rules: it
// pardons everything that failed before it, whichever rule that was, and
// has no effect on the rules added after it. Use it on purpose.
//
// A nil rule makes the specification invalid. Unless on a nil
// specification returns a new, invalid one.
func (s *Specification[T]) Unless(rule Rule[T]) *Specification[T] {
	return s.extended(step[T]{kind: stepUnless, rule: rule})
}

// AndNot returns a new specification that adds a rule the candidate must
// not satisfy, and leaves the receiver unchanged. When the rule passes the
// candidate, violation is added to the ones accumulated so far; when the
// rule fails, nothing is added and its error is discarded. A specification
// built with [NewFirstFailureSpecification] does not call the rule while
// it carries a violation.
//
// A nil rule makes the specification invalid, and so does a violation
// that is nil or holds a nil pointer. AndNot on a nil specification
// returns a new, invalid one.
func (s *Specification[T]) AndNot(rule Rule[T], violation error) *Specification[T] {
	return s.extended(step[T]{kind: stepAndNot, rule: rule, violation: violation})
}

// SatisfiedBy applies the rules to candidate in the order they were added
// and returns nil when the candidate is valid. Otherwise a specification
// built with [NewSpecification] returns every violation, and one built
// with [NewFirstFailureSpecification] returns the first violation alone.
//
// One violation alone is returned as the violation itself and not a
// wrapper of it, whichever constructor built the specification: it
// compares equal with == to the error the rule returned or to the
// violation given to AndNot. Several violations are returned joined with
// errors.Join, so errors.Is matches each one and the message lists them
// one per line, in the order of the rules.
//
// SatisfiedBy returns [ErrInvalidSpecification] and calls no rule when the
// specification is nil, the zero value, or was given a nil rule or a
// violation that is nil or holds a nil pointer.
//
// SatisfiedBy changes nothing in the specification and is safe for
// concurrent use.
func (s *Specification[T]) SatisfiedBy(candidate T) error {
	if s == nil || s.invalid || s.steps.empty() {
		return ErrInvalidSpecification
	}

	return s.steps.evaluate(candidate, s.firstFailure)
}

// extended returns a new specification that holds the steps of s followed
// by added, and leaves s unchanged. A nil specification yields a new,
// invalid one, and the zero value stays invalid, because it has no first
// rule.
func (s *Specification[T]) extended(added step[T]) *Specification[T] {
	if s == nil {
		return &Specification[T]{invalid: true}
	}

	return &Specification[T]{
		steps:        s.steps.with(added),
		firstFailure: s.firstFailure,
		invalid:      s.invalid || s.steps.empty() || !added.valid(),
	}
}

// steps is the list of the steps of a specification, in the order they
// were added.
type steps[T any] []step[T]

// with returns a new list holding the steps of s followed by added. It
// shares no storage that s can reach, so two value copies of one
// specification, or two specifications extended from one, never write
// each other's steps.
func (s steps[T]) with(added step[T]) steps[T] {
	return append(slices.Clip(s), added)
}

// empty reports whether the list has no step.
func (s steps[T]) empty() bool {
	return len(s) == 0
}

// evaluate applies each step to candidate in order, handing each one the
// violations accumulated by the steps before it, and returns what the last
// one leaves.
func (s steps[T]) evaluate(candidate T, firstFailure bool) error {
	var accumulated error
	for _, current := range s {
		accumulated = current.apply(candidate, accumulated, firstFailure)
	}

	return accumulated
}

// stepKind says what a step does with its rule.
type stepKind int

const (
	// stepAnd is a rule the candidate must satisfy.
	stepAnd stepKind = iota
	// stepUnless is a rule that pardons the violations before it.
	stepUnless
	// stepAndNot is a rule the candidate must not satisfy.
	stepAndNot
)

// step is one rule of a specification and what to do with it. The
// violation is the one a stepAndNot adds.
type step[T any] struct {
	kind      stepKind
	rule      Rule[T]
	violation error
}

// valid reports whether the step has what its kind needs: a rule, and for
// a stepAndNot a violation too, one that is neither nil nor a nil pointer
// held as an error.
func (s step[T]) valid() bool {
	if s.rule == nil {
		return false
	}

	return s.kind != stepAndNot || !isNil(s.violation)
}

// apply applies the step to candidate and returns the violations
// accumulated after it, given the ones accumulated before it. In
// first-failure mode a step other than a stepUnless is applied only while
// nothing has accumulated, so its violation is returned as it is, with no
// join. Otherwise its violation is joined to the accumulated ones only
// when there are both.
func (s step[T]) apply(candidate T, accumulated error, firstFailure bool) error {
	switch {
	case s.kind == stepUnless:
		return s.pardon(candidate, accumulated)
	case firstFailure && accumulated != nil:
		return accumulated
	case firstFailure:
		return s.violated(candidate)
	default:
		return joined(accumulated, s.violated(candidate))
	}
}

// joined returns the violations accumulated so far followed by found. When
// either is nil the other is returned as it is, so one violation alone is
// never wrapped; when neither is, they are joined with errors.Join.
func joined(accumulated, found error) error {
	if accumulated == nil {
		return found
	}
	if found == nil {
		return accumulated
	}

	return errors.Join(accumulated, found)
}

// violated returns the violation the step finds in candidate, or nil when
// it finds none: for a stepAndNot the violation of the step, and otherwise
// the error the rule returned.
func (s step[T]) violated(candidate T) error {
	if s.kind == stepAndNot {
		return s.forbid(candidate)
	}

	return s.rule(candidate)
}

// pardon returns nil when nothing has failed or when the rule passes the
// candidate, and the accumulated violations otherwise. The rule is not
// called when nothing has failed, and its own error is discarded.
func (s step[T]) pardon(candidate T, accumulated error) error {
	if accumulated == nil || s.rule(candidate) == nil {
		return nil
	}

	return accumulated
}

// forbid returns the violation of the step when the rule passes the
// candidate, and nil when it fails.
func (s step[T]) forbid(candidate T) error {
	passed := s.rule(candidate) == nil
	if passed {
		return s.violation
	}

	return nil
}
