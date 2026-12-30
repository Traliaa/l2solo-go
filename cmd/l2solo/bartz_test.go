package main

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestBartzPreview(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "893"},
		{[]string{"--hf5-reference"}, "1000"},
		{[]string{"--fixed", "--limit", "72"}, "66"},
	} {
		cmd := bartzCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(append(tc.args, "--minutes", "6", "--start", "2026-12-30T23:57:00+03:00"))
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(&out).ReadAll()
		if err != nil || len(rows) != 7 || rows[6][2] != tc.want || rows[6][3] != "0" || rows[6][4] != "0" || !strings.HasPrefix(rows[6][0], "2026-12-31T00:02:00+03:00") {
			t.Fatalf("%v %v", rows, err)
		}
	}
}

func TestBartzProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		cmd := bartzCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		args := []string{"--profiles"}
		if reference {
			args = append(args, "--hf5-reference")
		}
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(&out).ReadAll()
		if err != nil || len(rows) < 2 || len(rows[0]) != 7 {
			t.Fatalf("invalid CSV: %v", err)
		}
		supported, excluded := 0, 0
		for _, row := range rows[1:] {
			if row[3] == "" {
				excluded++
			} else {
				supported++
			}
		}
		if supported != 893 || reference && excluded != 107 || !reference && excluded != 0 {
			t.Fatalf("reference=%v supported=%d excluded=%d", reference, supported, excluded)
		}
	}
}
