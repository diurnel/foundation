package estest_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

// The domain of a basket, whose facts hold a slice and an unexported
// field, to show that the repository of estest encodes them as
// production does.

// basketEvent is a fact of a basket, sealed by its unexported evolve.
type basketEvent interface {
	EventName() string
	evolve(b *basket)
}

// tagged is the fact that the basket was given tags.
type tagged struct {
	Tags []string
}

func (tagged) EventName() string { return "shop.Tagged" }

func (f tagged) evolve(b *basket) { b.tags = slices.Clone(f.Tags) }

// noted is the fact that a note was written, with an author that JSON
// does not encode because the field is unexported.
type noted struct {
	Text   string
	author string
}

func (noted) EventName() string { return "shop.Noted" }

func (f noted) evolve(b *basket) { b.note, b.author = f.Text, f.author }

// priced is the fact that the basket was given prices.
type priced struct {
	Prices map[string]int
}

func (priced) EventName() string { return "shop.Priced" }

func (f priced) evolve(b *basket) { b.prices = maps.Clone(f.Prices) }

// retagged is a fact whose EventName is the one of tagged by mistake.
type retagged struct {
	Tags []string
}

func (retagged) EventName() string { return "shop.Tagged" }

func (f retagged) evolve(b *basket) { b.tags = slices.Clone(f.Tags) }

// hooked is a fact with a func field, which JSON cannot encode.
type hooked struct {
	Hook func()
}

func (hooked) EventName() string { return "shop.Hooked" }

func (hooked) evolve(b *basket) { b.note = "hooked" }

// basket is the aggregate of these tests.
type basket struct {
	id     string
	tags   []string
	prices map[string]int
	note   string
	author string
}

func newBasket(id string) *basket { return &basket{id: id} }

// Evolve applies a fact decided before.
func (b *basket) Evolve(fact basketEvent) { fact.evolve(b) }

func newRecordedBaskets(t *testing.T) (*recorder, es.AggregateRepository[*basket, basketEvent]) {
	t.Helper()

	fake := &recorder{}
	repository := estest.NewRepository[*basket, basketEvent](fake, "basket", newBasket)
	if repository == nil {
		t.Fatalf("NewRepository returned nil; failures: %v", fake.failed())
	}

	return fake, repository
}

func TestNewRepositoryCodec(t *testing.T) {
	t.Run("ES-23 a slice of a fact mutated after Save leaves the replay as saved", func(t *testing.T) {
		fake, repository := newRecordedBaskets(t)
		ctx := t.Context()

		aggregate, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact := tagged{Tags: []string{"fruit", "fresh"}}
		aggregate.Evolve(fact)

		if _, saveErr := repository.Save(ctx, revision, fact); saveErr != nil {
			t.Fatalf("Save: %v", saveErr)
		}

		fact.Tags[0] = "mutated"

		replayed, _, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("second Load: %v", err)
		}

		if diff := cmp.Diff([]string{"fruit", "fresh"}, replayed.tags); diff != "" {
			t.Errorf("replayed tags (-want +got):\n%s", diff)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-23 a map of a fact mutated after Save leaves the replay as saved", func(t *testing.T) {
		fake, repository := newRecordedBaskets(t)
		ctx := t.Context()

		aggregate, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact := priced{Prices: map[string]int{"apple": 3}}
		aggregate.Evolve(fact)

		if _, saveErr := repository.Save(ctx, revision, fact); saveErr != nil {
			t.Fatalf("Save: %v", saveErr)
		}

		fact.Prices["apple"] = 99

		replayed, _, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("second Load: %v", err)
		}

		if diff := cmp.Diff(map[string]int{"apple": 3}, replayed.prices); diff != "" {
			t.Errorf("replayed prices (-want +got):\n%s", diff)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("two fact types under one EventName make the second Save return an error", func(t *testing.T) {
		fake, repository := newRecordedBaskets(t)
		ctx := t.Context()

		first, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact := tagged{Tags: []string{"fruit"}}
		first.Evolve(fact)

		if _, saveErr := repository.Save(ctx, revision, fact); saveErr != nil {
			t.Fatalf("Save of tagged: %v", saveErr)
		}

		second, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("second Load: %v", err)
		}

		clash := retagged{Tags: []string{"fresh"}}
		second.Evolve(clash)

		_, err = repository.Save(ctx, revision, clash)
		if err == nil || !strings.Contains(err.Error(), "the name was encoded with another type") {
			t.Errorf("Save of retagged returned %v, want an error that the name was encoded with another type", err)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("a fact with a func field makes Save return the error of encoding/json", func(t *testing.T) {
		fake, repository := newRecordedBaskets(t)
		ctx := t.Context()

		aggregate, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact := hooked{Hook: func() {}}
		aggregate.Evolve(fact)

		_, err = repository.Save(ctx, revision, fact)

		var unsupported *json.UnsupportedTypeError
		if !errors.As(err, &unsupported) {
			t.Errorf("Save returned %v, want an error that wraps a *json.UnsupportedTypeError", err)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-17 a field of a fact that JSON drops fails the test with the difference", func(t *testing.T) {
		fake, repository := newRecordedBaskets(t)
		ctx := t.Context()

		aggregate, revision, err := repository.Load(ctx, "b-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact := noted{Text: "ripe", author: "ada"}
		aggregate.Evolve(fact)

		if _, err := repository.Save(ctx, revision, fact); err != nil {
			t.Fatalf("Save: %v", err)
		}

		want := []string{"estest: Save of shop.Noted at version 1: no aggregate loaded with its revision equals the replay of its stream, so a fact was applied and not saved (one fact per command)\n" +
			"replayed: &{id:b-1 tags:[] prices:map[] note:ripe author:}\n" +
			"loaded:   &{id:b-1 tags:[] prices:map[] note:ripe author:ada}"}
		if diff := cmp.Diff(want, fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})
}
