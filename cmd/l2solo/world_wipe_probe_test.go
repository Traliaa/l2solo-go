package main

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestWorldWipeKernelProof(t *testing.T) {
	const dir = "/tmp/l2-101-1234567890abcdef"
	const header = "Num RefCount Protocol Flags Type St Inode Path\n"
	const listener = "0: 00000002 00000000 00010000 0001 01 103 " + dir + "/0.sock\n"
	const pending = "0: 00000002 00000000 00010000 0001 01 211 " + dir + "/2.sock\n"
	proof := wipeAttestation{Directory: dir, Inode: "103"}
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"only login", listener, true},
		{"other world", listener + strings.Replace(pending, "/2.sock", "/1.sock", 1), true},
		{"login replaced", strings.Replace(listener, "103 ", "104 ", 1), false},
		{"no login", pending, false},
		{"worker starting", listener + pending, false},
		{"orphan", listener + strings.Replace(pending, dir, "/run/l2-112-abcdefabcdef1234", 1), false},
		{"ambiguous listener", listener + listener, false},
		{"not listening", strings.Replace(listener, "00010000", "00000000", 1), false},
		{"corrupt", listener + "incomplete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if proof.absent(strings.NewReader(header+tc.body), 2) != tc.ok {
				t.Fatal(tc.name)
			}
		})
	}
	if proof.absent(io.MultiReader(strings.NewReader(header+listener), wipeReadError{}), 2) {
		t.Fatal("accepted incomplete kernel read")
	}
}

type wipeReadError struct{}

func (wipeReadError) Read([]byte) (int, error) { return 0, errors.New("short read") }
