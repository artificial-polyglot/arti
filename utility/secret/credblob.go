package secret

import (
	"strings"
	"unicode/utf16"
)

// decodeCredentialBlob turns a Windows credential's bytes into a string.  cmdkey and the
// Credential Manager window store the value as UTF-16LE; other tools store UTF-8 bytes.  arti's
// secrets are ASCII, so UTF-8 never has a zero byte, while ASCII in UTF-16LE always has one as its
// second byte.  It is in a file of its own, with no build constraint, so it is tested on any OS.
func decodeCredentialBlob(blob []byte) string {
	var value string
	if len(blob) >= 2 && len(blob)%2 == 0 && blob[1] == 0 {
		units := make([]uint16, len(blob)/2)
		for i := range units {
			units[i] = uint16(blob[2*i]) | uint16(blob[2*i+1])<<8
		}
		value = string(utf16.Decode(units))
	} else {
		value = string(blob)
	}
	return strings.TrimRight(value, "\x00\r\n")
}
