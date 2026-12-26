package protobuf_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/diurnel/foundation/marshaling"
	"github.com/diurnel/foundation/protobuf"
)

const blobName = "storage.Blob"

type notAMessage struct {
	Value []byte
}

func registered(t *testing.T) (*marshaling.Registry, marshaling.Type[wrapperspb.BytesValue]) {
	t.Helper()

	reg := marshaling.New()
	typ, err := marshaling.Register[wrapperspb.BytesValue](reg, blobName, protobuf.NewFormat())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	return reg, typ
}

func TestFormat(t *testing.T) {
	t.Run("PROTO-01 a message marshaled and unmarshaled under its name equals the original", func(t *testing.T) {
		reg, typ := registered(t)
		want := wrapperspb.Bytes([]byte("payload"))

		data, err := reg.Marshal(blobName, want)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if len(data) == 0 {
			t.Fatalf("Marshal returned no bytes for a message with a value")
		}

		byName, err := reg.Unmarshal(blobName, data)
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if diff := cmp.Diff(want, byName, protocmp.Transform()); diff != "" {
			t.Errorf("message by name (-want +got):\n%s", diff)
		}

		byType, err := typ.Unmarshal(data)
		if err != nil {
			t.Fatalf("Unmarshal through the identifier: %v", err)
		}
		if diff := cmp.Diff(want, byType, protocmp.Transform()); diff != "" {
			t.Errorf("message through the identifier (-want +got):\n%s", diff)
		}
	})

	t.Run("PROTO-02 unmarshals bytes of proto.Marshal into a message equal to the original", func(t *testing.T) {
		reg, _ := registered(t)
		want := wrapperspb.Bytes([]byte("payload"))
		data, err := proto.Marshal(want)
		if err != nil {
			t.Fatalf("proto.Marshal: %v", err)
		}

		got, err := reg.Unmarshal(blobName, data)
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
			t.Errorf("message differs from the original (-want +got):\n%s", diff)
		}
	})

	t.Run("PROTO-03 a type that is not a proto.Message returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[notAMessage](reg, blobName, protobuf.NewFormat())
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		if _, err := reg.Unmarshal(blobName, nil); !errors.Is(err, marshaling.ErrUnregistered) {
			t.Errorf("Unmarshal after the refusal: got %v, want ErrUnregistered: something was registered", err)
		}
	})

	t.Run("PROTO-04 bytes that are not a valid encoding return no value and an error", func(t *testing.T) {
		reg, typ := registered(t)
		invalid := []byte{0xff, 0xff, 0xff}

		v, err := reg.Unmarshal(blobName, invalid)
		if err == nil {
			t.Errorf("by name: returned no error for %x", invalid)
		}
		if v != nil {
			t.Errorf("by name: returned %v with the error", v)
		}

		got, err := typ.Unmarshal(invalid)
		if err == nil {
			t.Errorf("through the identifier: returned no error for %x", invalid)
		}
		if got != nil {
			t.Errorf("through the identifier: returned %v with the error", got)
		}
	})

	t.Run("PROTO-06 a message marshaled by value returns no bytes and ErrTypeMismatch", func(t *testing.T) {
		reg, _ := registered(t)
		// A message held by value, built by reflection because copying one
		// in source is what go vet forbids.
		byValue := reflect.ValueOf(wrapperspb.Bytes([]byte("payload"))).Elem().Interface()

		data, err := reg.Marshal(blobName, byValue)
		if !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("got %v, want ErrTypeMismatch", err)
		}
		if data != nil {
			t.Errorf("returned bytes %q with the error", data)
		}
	})
}
