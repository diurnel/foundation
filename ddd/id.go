package ddd

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// newID returns a UUID version 7 of RFC 9562 in its 36-character lowercase
// text form.
//
// The first 48 bits are now as Unix time in milliseconds, big-endian; the
// rest is random, apart from the version and the variant bits.
func newID(now time.Time) string {
	var id [16]byte

	millis := uint64(now.UnixMilli())
	id[0] = byte(millis >> 40)
	id[1] = byte(millis >> 32)
	id[2] = byte(millis >> 24)
	id[3] = byte(millis >> 16)
	id[4] = byte(millis >> 8)
	id[5] = byte(millis)

	_, _ = rand.Read(id[6:])

	id[6] = id[6]&0x0f | 0x70
	id[8] = id[8]&0x3f | 0x80

	var text [36]byte
	hex.Encode(text[0:8], id[0:4])
	text[8] = '-'
	hex.Encode(text[9:13], id[4:6])
	text[13] = '-'
	hex.Encode(text[14:18], id[6:8])
	text[18] = '-'
	hex.Encode(text[19:23], id[8:10])
	text[23] = '-'
	hex.Encode(text[24:36], id[10:16])

	return string(text[:])
}
