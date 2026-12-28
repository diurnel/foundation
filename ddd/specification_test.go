package ddd_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
)

// The violations the rules of these tests report.
var (
	errEmailMissing = errors.New("email is missing")
	errUnderage     = errors.New("applicant is underage")
	errBlocked      = errors.New("email is blocked")
	errNotBlocked   = errors.New("email is not on the block list")
	errNotStaff     = errors.New("applicant is not staff")
)

// violationError is a violation whose nil pointer is held as an error that
// is not equal to nil.
type violationError struct{}

func (*violationError) Error() string { return "violation held as a pointer" }

// signup is the candidate the specifications of these tests decide on.
type signup struct {
	Email string
	Age   int
}

// counter counts how many times the rules it built were called.
type counter struct {
	calls int
}

// rule returns a rule that counts the call and returns violation, which is
// nil for a rule that passes.
func (c *counter) rule(violation error) ddd.Rule[signup] {
	return func(signup) error {
		c.calls++
		return violation
	}
}

// passes is a rule every candidate satisfies.
func passes(signup) error { return nil }

// fails returns a rule no candidate satisfies, reporting violation.
func fails(violation error) ddd.Rule[signup] {
	return func(signup) error { return violation }
}

// emailPresent is satisfied by a signup that has an email.
func emailPresent(s signup) error {
	if s.Email == "" {
		return errEmailMissing
	}
	return nil
}

// adult is satisfied by a signup of 18 years or more.
func adult(s signup) error {
	if s.Age < 18 {
		return errUnderage
	}
	return nil
}

// onBlockList is satisfied by the one email that is blocked.
func onBlockList(s signup) error {
	if s.Email != "blocked@example.com" {
		return errNotBlocked
	}
	return nil
}

// staff is satisfied by a signup with an email of the staff domain.
func staff(s signup) error {
	if !strings.HasSuffix(s.Email, "@staff.example") {
		return errNotStaff
	}
	return nil
}

// message returns the message of err, or the empty string for nil.
func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// identical makes cmp hold an error equal to want only when it is one and
// the same value: values of the type want has are compared with ==, and an
// error of another type differs. An error that wraps want is therefore not
// identical to it.
func identical(want error) cmp.Option {
	return cmpopts.EquateComparable(want)
}

// constructors are the two ways of building a specification, by name.
func constructors() map[string]func(ddd.Rule[signup]) *ddd.Specification[signup] {
	return map[string]func(ddd.Rule[signup]) *ddd.Specification[signup]{
		"NewSpecification":             ddd.NewSpecification[signup],
		"NewFirstFailureSpecification": ddd.NewFirstFailureSpecification[signup],
	}
}

func TestSpecification(t *testing.T) {
	candidate := signup{Email: "ada@example.com", Age: 36}

	t.Run("DDD-29 returns nil when every rule passes", func(t *testing.T) {
		for name, build := range constructors() {
			rules := &counter{}
			spec := build(rules.rule(nil)).
				And(rules.rule(nil)).
				AndNot(rules.rule(errBlocked), errBlocked)

			if err := spec.SatisfiedBy(candidate); err != nil {
				t.Errorf("%s: SatisfiedBy error = %v, want nil", name, err)
			}
			if rules.calls != 3 {
				t.Errorf("%s: rules called %d times, want 3", name, rules.calls)
			}
		}
	})

	t.Run("DDD-29 returns nil when the only rule passes", func(t *testing.T) {
		for name, build := range constructors() {
			spec := build(emailPresent)

			if err := spec.SatisfiedBy(candidate); err != nil {
				t.Errorf("%s: SatisfiedBy error = %v, want nil", name, err)
			}
		}
	})

	t.Run("DDD-29 gives each candidate its own result when reused", func(t *testing.T) {
		for name, build := range constructors() {
			spec := build(emailPresent).And(adult)

			if err := spec.SatisfiedBy(candidate); err != nil {
				t.Errorf("%s: first valid candidate: SatisfiedBy error = %v, want nil", name, err)
			}
			err := spec.SatisfiedBy(signup{Email: "", Age: 12})
			if !errors.Is(err, errEmailMissing) {
				t.Errorf("%s: invalid candidate: SatisfiedBy error = %v, want one matching %q", name, err, errEmailMissing)
			}
			if err := spec.SatisfiedBy(candidate); err != nil {
				t.Errorf("%s: valid candidate after an invalid one: SatisfiedBy error = %v, want nil", name, err)
			}
		}
	})

	t.Run("DDD-30 reports every violation, one per line in the order of the rules", func(t *testing.T) {
		spec := ddd.NewSpecification(fails(errEmailMissing)).
			And(passes).
			And(fails(errUnderage)).
			And(fails(errBlocked))

		err := spec.SatisfiedBy(candidate)
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the three violations")
		}
		for _, violation := range []error{errEmailMissing, errUnderage, errBlocked} {
			if !errors.Is(err, violation) {
				t.Errorf("SatisfiedBy error = %q, want one matching %q", err, violation)
			}
		}
		want := "email is missing\napplicant is underage\nemail is blocked"
		if diff := cmp.Diff(want, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-30 reports the violation of the only rule", func(t *testing.T) {
		spec := ddd.NewSpecification(emailPresent)

		err := spec.SatisfiedBy(signup{Email: "", Age: 36})
		if !errors.Is(err, errEmailMissing) {
			t.Fatalf("SatisfiedBy error = %v, want one matching %q", err, errEmailMissing)
		}
		if diff := cmp.Diff("email is missing", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-30 reports the rules a candidate fails and none it passes", func(t *testing.T) {
		spec := ddd.NewSpecification(emailPresent).And(adult).And(staff)

		err := spec.SatisfiedBy(signup{Email: "", Age: 12})
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the three violations")
		}
		for _, violation := range []error{errEmailMissing, errUnderage, errNotStaff} {
			if !errors.Is(err, violation) {
				t.Errorf("SatisfiedBy error = %q, want one matching %q", err, violation)
			}
		}
		want := "email is missing\napplicant is underage\napplicant is not staff"
		if diff := cmp.Diff(want, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		err = spec.SatisfiedBy(signup{Email: "", Age: 12 + 18})
		if errors.Is(err, errUnderage) {
			t.Errorf("SatisfiedBy error = %q, want none matching %q", err, errUnderage)
		}
		want = "email is missing\napplicant is not staff"
		if diff := cmp.Diff(want, message(err)); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-31 returns the first violation alone", func(t *testing.T) {
		spec := ddd.NewFirstFailureSpecification(passes).
			And(fails(errEmailMissing)).
			And(fails(errUnderage))

		err := spec.SatisfiedBy(candidate)
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the first violation")
		}
		if !errors.Is(err, errEmailMissing) {
			t.Errorf("SatisfiedBy error = %q, want one matching %q", err, errEmailMissing)
		}
		if errors.Is(err, errUnderage) {
			t.Errorf("SatisfiedBy error = %q, want none matching %q", err, errUnderage)
		}
		if diff := cmp.Diff("email is missing", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-31 returns the violation itself and not a wrapper of it", func(t *testing.T) {
		for name, tc := range map[string]struct {
			spec *ddd.Specification[signup]
			want error
		}{
			"rule of the constructor": {
				spec: ddd.NewFirstFailureSpecification(fails(errEmailMissing)).
					And(fails(errUnderage)),
				want: errEmailMissing,
			},
			"rule added with And after passing ones": {
				spec: ddd.NewFirstFailureSpecification(passes).
					And(passes).
					And(fails(errUnderage)).
					And(fails(errEmailMissing)),
				want: errUnderage,
			},
			"violation given to AndNot": {
				spec: ddd.NewFirstFailureSpecification(passes).
					AndNot(passes, errBlocked).
					And(fails(errUnderage)),
				want: errBlocked,
			},
		} {
			err := tc.spec.SatisfiedBy(candidate)
			if diff := cmp.Diff(tc.want, err, identical(tc.want)); diff != "" {
				t.Errorf("%s: SatisfiedBy error = %#v, want the violation itself, %#v (-want +got):\n%s", name, err, tc.want, diff)
			}
		}
	})

	t.Run("DDD-32 calls no later And or AndNot rule once it carries a violation", func(t *testing.T) {
		before, later := &counter{}, &counter{}
		spec := ddd.NewFirstFailureSpecification(before.rule(nil)).
			And(before.rule(errEmailMissing)).
			And(later.rule(errUnderage)).
			AndNot(later.rule(nil), errBlocked).
			And(later.rule(nil))

		err := spec.SatisfiedBy(candidate)
		if !errors.Is(err, errEmailMissing) {
			t.Errorf("SatisfiedBy error = %v, want one matching %q", err, errEmailMissing)
		}
		if before.calls != 2 {
			t.Errorf("rules up to the violation called %d times, want 2", before.calls)
		}
		if later.calls != 0 {
			t.Errorf("rules after the violation called %d times, want 0", later.calls)
		}
	})

	t.Run("DDD-32 calls no later And or AndNot rule when the first rule fails", func(t *testing.T) {
		later := &counter{}
		spec := ddd.NewFirstFailureSpecification(emailPresent).
			And(later.rule(nil)).
			And(adult).
			AndNot(later.rule(nil), errBlocked).
			And(later.rule(nil))

		err := spec.SatisfiedBy(signup{Email: "", Age: 12})
		if !errors.Is(err, errEmailMissing) {
			t.Errorf("SatisfiedBy error = %v, want one matching %q", err, errEmailMissing)
		}
		for _, violation := range []error{errUnderage, errBlocked} {
			if errors.Is(err, violation) {
				t.Errorf("SatisfiedBy error = %q, want none matching %q", err, violation)
			}
		}
		if diff := cmp.Diff("email is missing", message(err)); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
		if later.calls != 0 {
			t.Errorf("rules after the violation called %d times, want 0", later.calls)
		}
	})

	t.Run("DDD-33 discards every accumulated violation when the Unless rule passes", func(t *testing.T) {
		spec := ddd.NewSpecification(fails(errEmailMissing)).
			And(fails(errUnderage)).
			Unless(passes)

		if err := spec.SatisfiedBy(candidate); err != nil {
			t.Errorf("SatisfiedBy error = %q, want nil", err)
		}
	})

	t.Run("DDD-33 discards the violation of a first-failure specification when the Unless rule passes", func(t *testing.T) {
		rules := &counter{}
		spec := ddd.NewFirstFailureSpecification(fails(errEmailMissing)).
			Unless(rules.rule(nil)).
			And(rules.rule(nil))

		if err := spec.SatisfiedBy(candidate); err != nil {
			t.Errorf("SatisfiedBy error = %q, want nil", err)
		}
		if rules.calls != 2 {
			t.Errorf("the Unless rule and the rule after it called %d times, want 2", rules.calls)
		}
	})

	t.Run("DDD-33 does not call the Unless rule when nothing failed", func(t *testing.T) {
		for name, build := range constructors() {
			rules := &counter{}
			spec := build(emailPresent).Unless(rules.rule(errNotStaff))

			if err := spec.SatisfiedBy(candidate); err != nil {
				t.Errorf("%s: SatisfiedBy error = %q, want nil", name, err)
			}
			if rules.calls != 0 {
				t.Errorf("%s: the Unless rule called %d times, want 0", name, rules.calls)
			}
		}
	})

	t.Run("DDD-33 pardons, in a chain of And and Unless, the candidate the Unless rule passes", func(t *testing.T) {
		spec := ddd.NewSpecification(emailPresent).And(adult).Unless(staff)

		if err := spec.SatisfiedBy(signup{Email: "ada@example.com", Age: 36}); err != nil {
			t.Errorf("valid candidate: SatisfiedBy error = %q, want nil", err)
		}
		if err := spec.SatisfiedBy(signup{Email: "eve@staff.example", Age: 12}); err != nil {
			t.Errorf("underage staff: SatisfiedBy error = %q, want nil", err)
		}
	})

	t.Run("DDD-34 keeps the accumulated violations and discards the Unless rule's own", func(t *testing.T) {
		spec := ddd.NewSpecification(fails(errEmailMissing)).
			And(fails(errUnderage)).
			Unless(fails(errBlocked))

		err := spec.SatisfiedBy(candidate)
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the two accumulated violations")
		}
		if errors.Is(err, errBlocked) {
			t.Errorf("SatisfiedBy error = %q, want none matching %q", err, errBlocked)
		}
		want := "email is missing\napplicant is underage"
		if diff := cmp.Diff(want, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-34 keeps, in a chain of And and Unless, the violation of the candidate the Unless rule fails", func(t *testing.T) {
		spec := ddd.NewSpecification(emailPresent).And(adult).Unless(staff)

		err := spec.SatisfiedBy(signup{Email: "", Age: 36})
		if !errors.Is(err, errEmailMissing) {
			t.Fatalf("SatisfiedBy error = %v, want one matching %q", err, errEmailMissing)
		}
		if errors.Is(err, errNotStaff) {
			t.Errorf("SatisfiedBy error = %q, want none matching %q", err, errNotStaff)
		}
		if diff := cmp.Diff("email is missing", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-35 adds the violation given to AndNot when its rule passes", func(t *testing.T) {
		spec := ddd.NewSpecification(fails(errEmailMissing)).
			AndNot(passes, errBlocked)

		err := spec.SatisfiedBy(candidate)
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the two violations")
		}
		if !errors.Is(err, errBlocked) {
			t.Errorf("SatisfiedBy error = %q, want one matching %q", err, errBlocked)
		}
		want := "email is missing\nemail is blocked"
		if diff := cmp.Diff(want, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-35 adds the violation given to AndNot when nothing failed before", func(t *testing.T) {
		for name, build := range constructors() {
			spec := build(emailPresent).AndNot(onBlockList, errBlocked)

			err := spec.SatisfiedBy(signup{Email: "blocked@example.com", Age: 36})
			if !errors.Is(err, errBlocked) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, errBlocked)
			}
			if diff := cmp.Diff("email is blocked", message(err)); diff != "" {
				t.Errorf("%s: message differs (-want +got):\n%s", name, diff)
			}
		}
	})

	t.Run("DDD-48 returns the only violation itself and not a wrapper of it", func(t *testing.T) {
		for name, tc := range map[string]struct {
			spec *ddd.Specification[signup]
			want error
		}{
			"rule of the constructor": {
				spec: ddd.NewSpecification(fails(errEmailMissing)).
					And(passes).
					AndNot(fails(errNotBlocked), errBlocked),
				want: errEmailMissing,
			},
			"rule added with And among passing ones": {
				spec: ddd.NewSpecification(passes).
					And(passes).
					And(fails(errUnderage)).
					And(passes),
				want: errUnderage,
			},
			"violation given to AndNot": {
				spec: ddd.NewSpecification(passes).
					AndNot(passes, errBlocked).
					And(passes),
				want: errBlocked,
			},
		} {
			err := tc.spec.SatisfiedBy(candidate)
			if diff := cmp.Diff(tc.want, err, identical(tc.want)); diff != "" {
				t.Errorf("%s: SatisfiedBy error = %#v, want the violation itself, %#v (-want +got):\n%s", name, err, tc.want, diff)
			}
		}
	})

	t.Run("DDD-36 adds no violation when the rule given to AndNot fails", func(t *testing.T) {
		rules := &counter{}

		alone := ddd.NewSpecification(passes).
			AndNot(rules.rule(errNotBlocked), errBlocked)
		if err := alone.SatisfiedBy(candidate); err != nil {
			t.Errorf("SatisfiedBy error = %q, want nil", err)
		}

		afterViolation := ddd.NewSpecification(fails(errEmailMissing)).
			AndNot(rules.rule(errNotBlocked), errBlocked)
		err := afterViolation.SatisfiedBy(candidate)
		if err == nil {
			t.Fatal("SatisfiedBy error = nil, want the earlier violation")
		}
		if diff := cmp.Diff("email is missing", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
		if rules.calls != 2 {
			t.Errorf("rule given to AndNot called %d times, want 2", rules.calls)
		}
	})
}

func TestSpecificationInvalid(t *testing.T) {
	candidate := signup{Email: "ada@example.com", Age: 36}

	t.Run("DDD-37 the zero value is invalid", func(t *testing.T) {
		var spec ddd.Specification[signup]

		err := spec.SatisfiedBy(candidate)
		if !errors.Is(err, ddd.ErrInvalidSpecification) {
			t.Errorf("SatisfiedBy error = %v, want one matching %q", err, ddd.ErrInvalidSpecification)
		}
	})

	t.Run("DDD-37 the zero value stays invalid when extended and calls no rule", func(t *testing.T) {
		rules := &counter{}
		for name, extend := range map[string]func(*ddd.Specification[signup]) *ddd.Specification[signup]{
			"And": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.And(rules.rule(nil))
			},
			"Unless": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.Unless(rules.rule(nil))
			},
			"AndNot": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.AndNot(rules.rule(errNotBlocked), errBlocked)
			},
		} {
			var zero ddd.Specification[signup]
			spec := extend(&zero).And(rules.rule(errUnderage))

			err := spec.SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}
		}
		if rules.calls != 0 {
			t.Errorf("rules called %d times, want 0", rules.calls)
		}
	})

	t.Run("DDD-37 a nil specification is invalid", func(t *testing.T) {
		var spec *ddd.Specification[signup]

		err := spec.SatisfiedBy(candidate)
		if !errors.Is(err, ddd.ErrInvalidSpecification) {
			t.Errorf("SatisfiedBy error = %v, want one matching %q", err, ddd.ErrInvalidSpecification)
		}
	})

	t.Run("DDD-37 a nil specification extended is a new invalid one and calls no rule", func(t *testing.T) {
		rules := &counter{}
		for name, extend := range map[string]func(*ddd.Specification[signup]) *ddd.Specification[signup]{
			"And": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.And(rules.rule(nil))
			},
			"Unless": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.Unless(rules.rule(nil))
			},
			"AndNot": func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.AndNot(rules.rule(errNotBlocked), errBlocked)
			},
		} {
			var none *ddd.Specification[signup]
			spec := extend(none)
			if spec == nil {
				t.Fatalf("%s on a nil specification returned nil, want a new invalid specification", name)
			}

			err := spec.SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}

			err = spec.And(rules.rule(errUnderage)).SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s then And: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}
		}
		if rules.calls != 0 {
			t.Errorf("rules called %d times, want 0", rules.calls)
		}
	})

	t.Run("DDD-38 a nil rule makes the specification invalid and no rule is called", func(t *testing.T) {
		var none ddd.Rule[signup]
		for name, build := range map[string]func(rules *counter) *ddd.Specification[signup]{
			"NewSpecification": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewSpecification(none).And(rules.rule(errUnderage))
			},
			"NewFirstFailureSpecification": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewFirstFailureSpecification(none).And(rules.rule(errUnderage))
			},
			"And": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewSpecification(rules.rule(errEmailMissing)).And(none).And(rules.rule(nil))
			},
			"Unless": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewSpecification(rules.rule(errEmailMissing)).Unless(none).And(rules.rule(nil))
			},
			"AndNot": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewSpecification(rules.rule(errEmailMissing)).AndNot(none, errBlocked).And(rules.rule(nil))
			},
			"And of a first-failure specification": func(rules *counter) *ddd.Specification[signup] {
				return ddd.NewFirstFailureSpecification(rules.rule(nil)).And(none).Unless(rules.rule(nil))
			},
		} {
			rules := &counter{}

			err := build(rules).SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}
			for _, violation := range []error{errEmailMissing, errUnderage} {
				if errors.Is(err, violation) {
					t.Errorf("%s: SatisfiedBy error = %q, want none matching %q", name, err, violation)
				}
			}
			if rules.calls != 0 {
				t.Errorf("%s: valid rules called %d times, want 0", name, rules.calls)
			}
		}
	})

	t.Run("DDD-39 a nil violation given to AndNot makes the specification invalid and no rule is called", func(t *testing.T) {
		for name, build := range constructors() {
			rules := &counter{}
			spec := build(rules.rule(errEmailMissing)).
				AndNot(rules.rule(nil), nil).
				And(rules.rule(errUnderage))

			err := spec.SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}
			for _, violation := range []error{errEmailMissing, errUnderage} {
				if errors.Is(err, violation) {
					t.Errorf("%s: SatisfiedBy error = %q, want none matching %q", name, err, violation)
				}
			}
			if rules.calls != 0 {
				t.Errorf("%s: rules called %d times, want 0", name, rules.calls)
			}
		}
	})

	t.Run("DDD-39 a nil pointer held as the violation given to AndNot makes the specification invalid and no rule is called", func(t *testing.T) {
		for name, build := range constructors() {
			rules := &counter{}
			var held *violationError
			spec := build(rules.rule(errEmailMissing)).
				AndNot(rules.rule(nil), held).
				And(rules.rule(errUnderage))

			err := spec.SatisfiedBy(candidate)
			if !errors.Is(err, ddd.ErrInvalidSpecification) {
				t.Errorf("%s: SatisfiedBy error = %v, want one matching %q", name, err, ddd.ErrInvalidSpecification)
			}
			for _, violation := range []error{errEmailMissing, errUnderage} {
				if errors.Is(err, violation) {
					t.Errorf("%s: SatisfiedBy error = %q, want none matching %q", name, err, violation)
				}
			}
			if rules.calls != 0 {
				t.Errorf("%s: rules called %d times, want 0", name, rules.calls)
			}
		}
	})
}

func TestSpecificationCopy(t *testing.T) {
	candidate := signup{Email: "ada@example.com", Age: 36}

	t.Run("DDD-47 value copies extended with different rules each apply their own rule", func(t *testing.T) {
		original := ddd.NewSpecification(passes).And(passes).And(passes)
		first, second := *original, *original
		a := first.And(fails(errEmailMissing))
		b := second.And(fails(errUnderage))

		err := a.SatisfiedBy(candidate)
		if !errors.Is(err, errEmailMissing) {
			t.Errorf("first copy: SatisfiedBy error = %v, want one matching %q", err, errEmailMissing)
		}
		if errors.Is(err, errUnderage) {
			t.Errorf("first copy: SatisfiedBy error = %q, want none matching %q", err, errUnderage)
		}

		err = b.SatisfiedBy(candidate)
		if !errors.Is(err, errUnderage) {
			t.Errorf("second copy: SatisfiedBy error = %v, want one matching %q", err, errUnderage)
		}
		if errors.Is(err, errEmailMissing) {
			t.Errorf("second copy: SatisfiedBy error = %q, want none matching %q", err, errEmailMissing)
		}

		if err := original.SatisfiedBy(candidate); err != nil {
			t.Errorf("original: SatisfiedBy error = %q, want nil", err)
		}
	})
}

func TestSpecificationImmutable(t *testing.T) {
	candidates := []signup{
		{Email: "", Age: 12},
		{Email: "ada@example.com", Age: 12},
		{Email: "ada@example.com", Age: 36},
		{Email: "blocked@example.com", Age: 36},
		{Email: "eve@staff.example", Age: 12},
	}
	results := func(spec *ddd.Specification[signup]) []string {
		got := make([]string, len(candidates))
		for i, candidate := range candidates {
			got[i] = message(spec.SatisfiedBy(candidate))
		}
		return got
	}

	for name, tc := range map[string]struct {
		extend func(*ddd.Specification[signup]) *ddd.Specification[signup]
		want   []string
	}{
		"DDD-70 AndNot leaves the receiver unchanged and returns another specification with the rule": {
			extend: func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.AndNot(onBlockList, errBlocked)
			},
			want: []string{
				"email is missing\napplicant is underage",
				"applicant is underage",
				"",
				"email is blocked",
				"applicant is underage",
			},
		},
		"DDD-70 Unless leaves the receiver unchanged and returns another specification with the rule": {
			extend: func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.Unless(staff)
			},
			want: []string{
				"email is missing\napplicant is underage",
				"applicant is underage",
				"",
				"",
				"",
			},
		},
		"DDD-70 And leaves the receiver unchanged and returns another specification with the rule": {
			extend: func(s *ddd.Specification[signup]) *ddd.Specification[signup] {
				return s.And(staff)
			},
			want: []string{
				"email is missing\napplicant is underage\napplicant is not staff",
				"applicant is underage\napplicant is not staff",
				"applicant is not staff",
				"applicant is not staff",
				"applicant is underage",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			receiver := ddd.NewSpecification(emailPresent).And(adult)
			before := results(receiver)

			extended := tc.extend(receiver)

			if extended == receiver {
				t.Fatal("returned specification is the receiver, want another one")
			}
			if diff := cmp.Diff(before, results(receiver)); diff != "" {
				t.Errorf("receiver results changed by the call (-before +after):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, results(extended)); diff != "" {
				t.Errorf("returned specification results differ (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSpecificationConcurrency(t *testing.T) {
	candidates := []signup{
		{Email: "", Age: 12},
		{Email: "", Age: 36},
		{Email: "ada@example.com", Age: 12},
		{Email: "ada@example.com", Age: 36},
		{Email: "blocked@example.com", Age: 12},
		{Email: "blocked@example.com", Age: 36},
		{Email: "eve@staff.example", Age: 12},
		{Email: "eve@staff.example", Age: 36},
	}

	for name, tc := range map[string]struct {
		build func(ddd.Rule[signup]) *ddd.Specification[signup]
		alone []string
	}{
		"DDD-40 NewSpecification gives each candidate, from many goroutines, the result it has alone": {
			build: ddd.NewSpecification[signup],
			alone: []string{
				"email is missing\napplicant is underage",
				"email is missing",
				"applicant is underage",
				"",
				"applicant is underage\nemail is blocked",
				"email is blocked",
				"",
				"",
			},
		},
		"DDD-40 NewFirstFailureSpecification gives each candidate, from many goroutines, the result it has alone": {
			build: ddd.NewFirstFailureSpecification[signup],
			alone: []string{
				"email is missing",
				"email is missing",
				"applicant is underage",
				"",
				"applicant is underage",
				"email is blocked",
				"",
				"",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			const (
				workersPerCandidate = 8
				evaluations         = 50
			)
			spec := tc.build(emailPresent).
				And(adult).
				AndNot(onBlockList, errBlocked).
				Unless(staff)

			alone := make([]string, len(candidates))
			for i, candidate := range candidates {
				alone[i] = message(spec.SatisfiedBy(candidate))
			}
			if diff := cmp.Diff(tc.alone, alone); diff != "" {
				t.Fatalf("results of each candidate alone differ (-want +got):\n%s", diff)
			}

			workers := workersPerCandidate * len(candidates)
			want := make([][]string, workers)
			got := make([][]string, workers)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for w := range workers {
				candidate := candidates[w%len(candidates)]
				want[w] = make([]string, evaluations)
				got[w] = make([]string, evaluations)
				for i := range evaluations {
					want[w][i] = alone[w%len(candidates)]
				}
				wg.Go(func() {
					<-start
					for i := range evaluations {
						got[w][i] = message(spec.SatisfiedBy(candidate))
					}
				})
			}
			close(start)
			wg.Wait()

			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("results from many goroutines differ from each candidate alone (-want +got):\n%s", diff)
			}
		})
	}
}
