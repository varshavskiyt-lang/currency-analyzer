package analyzer

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

type ComparisonRelation string

const (
	RelationGreater ComparisonRelation = "greater"
	RelationLess    ComparisonRelation = "less"
	RelationEqual   ComparisonRelation = "equal"
)

type MetricComparison struct {
	First      float64            "json:\"first\""
	Second     float64            "json:\"second\""
	Difference float64            "json:\"difference\""
	Relation   ComparisonRelation "json:\"relation\""
}

type ItemComparison struct {
	Index       int                "json:\"index\""
	FirstValue  float64            "json:\"firstValue\""
	SecondValue float64            "json:\"secondValue\""
	Difference  float64            "json:\"difference\""
	Relation    ComparisonRelation "json:\"relation\""
}

type ComparisonSummary struct {
	GreaterCount    int                "json:\"greaterCount\""
	LessCount       int                "json:\"lessCount\""
	EqualCount      int                "json:\"equalCount\""
	OverallRelation ComparisonRelation "json:\"overallRelation\""
	Verdict         string             "json:\"verdict\""
}

type ComparisonReport struct {
	SchemaVersion int               "json:\"schemaVersion\""
	Variant       string            "json:\"variant\""
	GeneratedAt   string            "json:\"generatedAt\""
	FirstSubject  string            "json:\"firstSubject\""
	SecondSubject string            "json:\"secondSubject\""
	FirstCount    int               "json:\"firstCount\""
	SecondCount   int               "json:\"secondCount\""
	ComparedCount int               "json:\"comparedCount\""
	Summary       ComparisonSummary "json:\"summary\""
	Average       MetricComparison  "json:\"average\""
	Min           MetricComparison  "json:\"min\""
	Max           MetricComparison  "json:\"max\""
	Sum           MetricComparison  "json:\"sum\""
	Pairs         []ItemComparison  "json:\"pairs\""
}

func compareFloat(first, second float64) (float64, ComparisonRelation) {
	diff := math.Round((first-second)*1e6) / 1e6
	if math.Abs(first-second) <= 1e-9 {
		return 0, RelationEqual
	}
	if first > second {
		return diff, RelationGreater
	}
	return diff, RelationLess
}

func buildMetric(first, second float64) MetricComparison {
	diff, rel := compareFloat(first, second)
	return MetricComparison{First: first, Second: second, Difference: diff, Relation: rel}
}

func CompareDatasets(first, second DatasetFile, generatedAt time.Time) (ComparisonReport, error) {
	s1, r1, _, err := ValidateAndAnalyze(first)
	if err != nil {
		return ComparisonReport{}, fmt.Errorf("некоректний перший файл: %w", err)
	}
	s2, r2, _, err := ValidateAndAnalyze(second)
	if err != nil {
		return ComparisonReport{}, fmt.Errorf("некоректний другий файл: %w", err)
	}
	rates1, rates2 := s1.Rates(), s2.Rates()
	n := len(rates1)
	if len(rates2) < n {
		n = len(rates2)
	}
	pairs := make([]ItemComparison, 0, n)
	var gt, lt, eq int
	for i := 0; i < n; i++ {
		diff, rel := compareFloat(rates1[i], rates2[i])
		if rel == RelationGreater {
			gt++
		} else if rel == RelationLess {
			lt++
		} else {
			eq++
		}
		pairs = append(pairs, ItemComparison{Index: i + 1, FirstValue: rates1[i], SecondValue: rates2[i], Difference: diff, Relation: rel})
	}
	avg := buildMetric(r1.Average, r2.Average)
	verdict := fmt.Sprintf("Середнє %s дорівнює %s", first.Subject, second.Subject)
	if avg.Relation == RelationGreater {
		verdict = fmt.Sprintf("Перша пара (%s) у середньому більша за другу (%s)", first.Subject, second.Subject)
	} else if avg.Relation == RelationLess {
		verdict = fmt.Sprintf("Перша пара (%s) у середньому менша за другу (%s)", first.Subject, second.Subject)
	}
	return ComparisonReport{
		SchemaVersion: CurrentSchemaVersion,
		Variant:       ExpectedVariant,
		GeneratedAt:   generatedAt.UTC().Format(time.RFC3339),
		FirstSubject:  first.Subject,
		SecondSubject: second.Subject,
		FirstCount:    len(rates1),
		SecondCount:   len(rates2),
		ComparedCount: n,
		Summary:       ComparisonSummary{GreaterCount: gt, LessCount: lt, EqualCount: eq, OverallRelation: avg.Relation, Verdict: verdict},
		Average:       avg,
		Min:           buildMetric(r1.Min, r2.Min),
		Max:           buildMetric(r1.Max, r2.Max),
		Sum:           buildMetric(r1.Sum, r2.Sum),
		Pairs:         pairs,
	}, nil
}

func MarshalComparison(report ComparisonReport) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, 10), nil
}
