package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMixedCaseASCIIKeywords(t *testing.T) {
	mixed := []byte("SoLid My Name\r\nFaCeT nORMal 0 0 1 OuTer lOOp\nVERTEX 0 0 0\nVerteX 1 0 0\nveRtex 0 1 0\nENDLoop endFACET\nENDSoLID My Name\n")
	for _, tc := range []struct {
		name  string
		input []byte
		code  int
	}{
		{"mixed case", mixed, 1},
		{"mismatched footer name", bytes.Replace(mixed, []byte("My Name"), []byte("my name"), 1), 2},
		{"trailing data", append(bytes.Clone(mixed), 'x'), 2},
		{"missing loop", bytes.Replace(mixed, []byte("lOOp"), nil, 1), 2},
		{"missing vertex", bytes.Replace(mixed, []byte("VerteX 1 0 0"), nil, 1), 2},
		{"incomplete footer", bytes.Replace(mixed, []byte("ENDSoLID"), []byte("ENDSoLI"), 1), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := invoke("inspect", "--json", testFile(t, "mixed.stl", tc.input))
			if code != tc.code || code == 1 && (!strings.Contains(stdout, `"boundary_edges":3`) || stderr != "") || code == 2 && (stdout != "" || !strings.Contains(stderr, "malformed STL")) {
				t.Fatalf("got %d %q %q", code, stdout, stderr)
			}
		})
	}
}
