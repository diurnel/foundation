package ddd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

func TestMetadata(t *testing.T) {
	t.Run("DDD-18 Keys returns each key exactly once", func(t *testing.T) {
		metadata := ddd.Metadata{"tenant": "acme", "attempt": 2}
		metadata.Set("correlation-id", "c-1")
		metadata.Set("tenant", "globex")
		metadata.Set("causation-id", "k-9")
		metadata.Del("attempt")

		want := []string{"causation-id", "correlation-id", "tenant"}
		if diff := cmp.Diff(want, metadata.Keys()); diff != "" {
			t.Errorf("Keys (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-18 Keys returns no key for an empty Metadata", func(t *testing.T) {
		for title, metadata := range map[string]ddd.Metadata{
			"an empty Metadata": {},
			"a nil Metadata":    nil,
		} {
			if keys := metadata.Keys(); len(keys) != 0 {
				t.Errorf("%s: Keys = %v, want none", title, keys)
			}
		}
	})

	t.Run("Get returns the value stored by Set", func(t *testing.T) {
		metadata := ddd.Metadata{}
		metadata.Set("correlation-id", "c-1")
		metadata.Set("attempt", 2)

		if diff := cmp.Diff(any("c-1"), metadata.Get("correlation-id")); diff != "" {
			t.Errorf("Get(correlation-id) (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(any(2), metadata.Get("attempt")); diff != "" {
			t.Errorf("Get(attempt) (-want +got):\n%s", diff)
		}
	})

	t.Run("Get returns nil for a key that is absent", func(t *testing.T) {
		metadata := ddd.Metadata{"correlation-id": "c-1"}

		if got := metadata.Get("tenant"); got != nil {
			t.Errorf("Get(tenant) = %v, want nil", got)
		}
	})

	t.Run("Set replaces the value stored under a key", func(t *testing.T) {
		metadata := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}

		metadata.Set("tenant", "globex")

		if diff := cmp.Diff(any("globex"), metadata.Get("tenant")); diff != "" {
			t.Errorf("Get(tenant) (-want +got):\n%s", diff)
		}
		want := ddd.Metadata{"correlation-id": "c-1", "tenant": "globex"}
		if diff := cmp.Diff(want, metadata); diff != "" {
			t.Errorf("metadata after Set (-want +got):\n%s", diff)
		}
	})

	t.Run("Del removes a key and its value", func(t *testing.T) {
		metadata := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}

		metadata.Del("correlation-id")

		if got := metadata.Get("correlation-id"); got != nil {
			t.Errorf("Get(correlation-id) = %v, want nil", got)
		}
		want := ddd.Metadata{"tenant": "acme"}
		if diff := cmp.Diff(want, metadata); diff != "" {
			t.Errorf("metadata after Del (-want +got):\n%s", diff)
		}
	})

	t.Run("Del does nothing for a key that is absent", func(t *testing.T) {
		metadata := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}

		metadata.Del("attempt")

		want := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}
		if diff := cmp.Diff(want, metadata); diff != "" {
			t.Errorf("metadata after Del (-want +got):\n%s", diff)
		}
	})
}
