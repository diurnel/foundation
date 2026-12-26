package marshaling_test

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/marshaling"
)

func TestConcurrency(t *testing.T) {
	t.Run("MARSH-15 concurrent registrations do not disturb marshal and unmarshal calls of a registered name", func(t *testing.T) {
		const (
			writers        = 8
			namesPerWriter = 50
			readers        = 8
			callsPerReader = 200
		)

		reg, typ := registered(t)
		value := placedOrder()
		wantBytes, err := json.Marshal(&value)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		newName := func(writer, n int) string {
			return fmt.Sprintf("ordering.Concurrent-%d-%d", writer, n)
		}

		start := make(chan struct{})
		var wg sync.WaitGroup

		for w := range writers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start

				for n := range namesPerWriter {
					name := newName(w, n)
					registeredType, err := marshaling.Register[orderCancelled](reg, name, marshaling.NewJSON())
					if err != nil {
						t.Errorf("Register(%q): %v", name, err)
						continue
					}
					if registeredType.Name() != name {
						t.Errorf("Register(%q) returned an identifier named %q", name, registeredType.Name())
					}
				}
			}()
		}

		for r := range readers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start

				for call := range callsPerReader {
					local := placedOrder()

					byName, err := reg.Marshal(orderPlacedName, &local)
					if err != nil {
						t.Errorf("reader %d, call %d: Marshal by name: %v", r, call, err)
					} else if diff := cmp.Diff(string(wantBytes), string(byName)); diff != "" {
						t.Errorf("reader %d, call %d: bytes by name (-want +got):\n%s", r, call, diff)
					}

					byType, err := typ.Marshal(&local)
					if err != nil {
						t.Errorf("reader %d, call %d: Marshal through the identifier: %v", r, call, err)
					} else if diff := cmp.Diff(string(wantBytes), string(byType)); diff != "" {
						t.Errorf("reader %d, call %d: bytes through the identifier (-want +got):\n%s", r, call, diff)
					}

					got, err := reg.Unmarshal(orderPlacedName, wantBytes)
					if err != nil {
						t.Errorf("reader %d, call %d: Unmarshal by name: %v", r, call, err)
					} else if diff := cmp.Diff(&value, got); diff != "" {
						t.Errorf("reader %d, call %d: value by name (-want +got):\n%s", r, call, diff)
					}

					typed, err := typ.Unmarshal(wantBytes)
					if err != nil {
						t.Errorf("reader %d, call %d: Unmarshal through the identifier: %v", r, call, err)
					} else if diff := cmp.Diff(&value, typed); diff != "" {
						t.Errorf("reader %d, call %d: value through the identifier (-want +got):\n%s", r, call, diff)
					}
				}
			}()
		}

		close(start)
		wg.Wait()

		// Every name registered meanwhile is there, with its own type.
		for w := range writers {
			for n := range namesPerWriter {
				name := newName(w, n)
				got, err := reg.Unmarshal(name, []byte(`{"order_id":"42","reason":"late"}`))
				if err != nil {
					t.Errorf("Unmarshal(%q) after the concurrent registrations: %v", name, err)
					continue
				}
				if diff := cmp.Diff(&orderCancelled{OrderID: "42", Reason: "late"}, got); diff != "" {
					t.Errorf("value under %q (-want +got):\n%s", name, diff)
				}
			}
		}
	})
}
