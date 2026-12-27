package scanner

import (
	"testing"
)

func FuzzJSONHelpers(f *testing.F) {
	f.Add([]byte(`{"a": "http://x", // comment\n "b": [1,2,]}`))
	f.Add([]byte("/* block */ {mcpServers: {a: {command: 'npx'}}}"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		stripped, _ := stripJSONComments(string(data))
		norm, _ := normalizeJSON5(stripped)
		if norm != "" {
			_, _, _ = decodeJSON([]byte(norm), true)
		}
	})
}
