package stellar

import (
	"encoding/hex"
	"strings"
	"testing"
)

// FuzzParseHashHex feeds arbitrary strings through the wasm-hash parser. The
// input comes from the deployment history and the CLI, so the parser must
// reject bad input with an error rather than panic, whatever the string holds.
func FuzzParseHashHex(f *testing.F) {
	valid := hex.EncodeToString(make([]byte, 32))

	f.Add(valid)
	f.Add(strings.ToUpper(valid))
	f.Add("0x" + valid)
	f.Add("")
	f.Add("zzzz")
	f.Add("abcd")
	f.Add(valid + "00")
	f.Add(strings.Repeat("f", 64))
	f.Add("  " + valid + "  ")
	f.Add(string([]byte{0xff, 0x00, 0x13, 0x37}))
	f.Add("\n\t" + valid + "\r\n")
	f.Add(valid[:63])
	f.Add(valid[:63] + "g")
	f.Add("0X" + valid)
	f.Add(strings.Repeat("g", 64))

	f.Fuzz(func(_ *testing.T, s string) {
		// ParseHashHex returns an error for anything that is not exactly 32
		// bytes of hex; the only property that must hold for every input is
		// that it does not panic.
		_, _ = ParseHashHex(s)
	})
}
