package protobuf_test

import (
	"fmt"

	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/diurnel/foundation/marshaling"
	"github.com/diurnel/foundation/protobuf"
)

// Register a generated message with the protobuf format, marshal it through
// the typed identifier, and unmarshal the bytes holding only the name.
func Example() {
	reg := marshaling.New()

	document, err := marshaling.Register[wrapperspb.BytesValue](reg, "archive.Document", protobuf.NewFormat())
	if err != nil {
		fmt.Println(err)
		return
	}

	data, err := document.Marshal(wrapperspb.Bytes([]byte("payload")))
	if err != nil {
		fmt.Println(err)
		return
	}

	message, err := marshaling.UnmarshalAs[*wrapperspb.BytesValue](reg, document.Name(), data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(document.Name())
	fmt.Println(string(message.GetValue()))

	// Output:
	// archive.Document
	// payload
}
