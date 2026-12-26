package marshaling_test

import (
	"errors"
	"fmt"

	"github.com/diurnel/foundation/marshaling"
)

type invoiceIssued struct {
	InvoiceID string `json:"invoice_id"`
	Amount    int    `json:"amount"`
}

type paymentReceived struct {
	InvoiceID string `json:"invoice_id"`
}

// Key names the type, so RegisterKeyed needs no name.
func (paymentReceived) Key() string { return "billing.PaymentReceived" }

// Register a type, marshal a value through the typed identifier, and
// unmarshal the bytes holding only the name.
func Example() {
	reg := marshaling.New()

	issued, err := marshaling.Register[invoiceIssued](reg, "billing.InvoiceIssued", marshaling.NewJSON())
	if err != nil {
		fmt.Println(err)
		return
	}

	data, err := issued.Marshal(&invoiceIssued{InvoiceID: "INV-1", Amount: 250})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(data))

	v, err := reg.Unmarshal("billing.InvoiceIssued", data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%T %+v\n", v, v)

	// Output:
	// {"invoice_id":"INV-1","amount":250}
	// *marshaling_test.invoiceIssued &{InvoiceID:INV-1 Amount:250}
}

// A type that has the method Key is registered under the name it returns.
func ExampleRegisterKeyed() {
	reg := marshaling.New()

	received, err := marshaling.RegisterKeyed[paymentReceived](reg, marshaling.NewJSON())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(received.Name())

	payment, err := received.Unmarshal([]byte(`{"invoice_id":"INV-1"}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(payment.InvoiceID)

	// Output:
	// billing.PaymentReceived
	// INV-1
}

// A caller that holds only a name asks for the type it expects and gets the
// value as that type, or an error when the name holds something else.
func ExampleUnmarshalAs() {
	reg := marshaling.New()
	if _, err := marshaling.Register[invoiceIssued](reg, "billing.InvoiceIssued", marshaling.NewJSON()); err != nil {
		fmt.Println(err)
		return
	}
	data := []byte(`{"invoice_id":"INV-1","amount":250}`)

	issued, err := marshaling.UnmarshalAs[*invoiceIssued](reg, "billing.InvoiceIssued", data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(issued.Amount)

	_, err = marshaling.UnmarshalAs[*paymentReceived](reg, "billing.InvoiceIssued", data)
	fmt.Println(errors.Is(err, marshaling.ErrTypeMismatch))

	// Output:
	// 250
	// true
}
