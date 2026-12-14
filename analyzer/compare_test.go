package analyzer

import (
	"testing"
	"time"
)

func TestCompareDatasets(t *testing.T) {
	var now time.Time
	var a = NewDatasetFile("GBP/USD", []float64{1.5, 1.2, 1.3, 1.4, 1.1}, now, true, 1)
	var b = NewDatasetFile("EUR/USD", []float64{1.1, 1.4, 1.3, 1.2, 1.5}, now, true, 2)
	var rep ComparisonReport
	var err error
	rep, err = CompareDatasets(a, b, now)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ComparedCount != 5 {
		t.Fatalf("got %d", rep.ComparedCount)
	}
}
