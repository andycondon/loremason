package testws

import (
	"crypto/sha256"
	"encoding/hex"
)

// SumHex is the SHA-256 of b in lowercase hexadecimal, the form a record's
// checksum field takes.
func SumHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
