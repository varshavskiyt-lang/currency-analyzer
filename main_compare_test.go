package main

import (
	"bytes"
	"encoding/json"
	"github.com/varshavskiyt-lang/currency-analyzer/analyzer"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareCommand(t *testing.T) {
	var dir = t.TempDir()
	var a = filepath.Join(dir, "a.json")
	var b = filepath.Join(dir, "b.json")
	var out = filepath.Join(dir, "out.json")
	var stdout, stderr bytes.Buffer
	if run([]string{"analyze", "--mode", "online", "--subject", "GBP/USD", "--count", "5", "--seed", "10", "--save", a}, &stdout, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	if run([]string{"analyze", "--mode", "online", "--subject", "EUR/USD", "--count", "5", "--seed", "20", "--save", b}, &stdout, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	if run([]string{"compare", "--first", a, "--second", b, "--output", out}, &stdout, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	var raw []byte
	var err error
	raw, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var rep analyzer.ComparisonReport
	err = json.Unmarshal(raw, &rep)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ComparedCount != 5 {
		t.Fatalf("got %d", rep.ComparedCount)
	}
}
