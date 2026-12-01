package cli

import (
	"crypto/sha256"
	"encoding/binary"
	"regexp"
)

// A sign-in accepts only a short account id. A profile saved before the API moved
// to short ids holds the long one.
var longAccountID = regexp.MustCompile(`^20[0-9]{5}[0-9a-f]{32}$`)

const shortAlphabet = "23456789abcdefghijkmnopqrstuvwxyz"

// shortAccountID returns the account's short id for a long one, and any other
// value as it is. The API derives the code from the long id alone: the first 7
// bytes of its SHA-256, modulo 33^10, as 10 base-33 digits.
func shortAccountID(id string) string {
	if !longAccountID.MatchString(id) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	n := (binary.BigEndian.Uint64(sum[:8]) >> 8) % 1_531_578_985_264_449
	code := make([]byte, 10)
	for i := len(code) - 1; i >= 0; i-- {
		code[i] = shortAlphabet[n%33]
		n /= 33
	}
	return "acc_" + string(code)
}
