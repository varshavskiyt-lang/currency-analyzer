package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/varshavskiyt-lang/currency-analyzer/analyzer"
)

const (
	CurrentSchemaVersion = 1
	ExpectedVariant      = "currency-analyzer"
	DefaultUnit          = "курс"
	ExpectedOrigin       = "generator"
	MaxInputBytes        = 1 << 20 // 1 MiB (1 048 576 байтів)
)

// DatasetFile описує суворий JSON-контракт для збереження та повторного аналізу котирувань.
type DatasetFile struct {
	SchemaVersion int       `json:"schemaVersion"`
	Variant       string    `json:"variant"`
	Subject       string    `json:"subject"`
	Unit          string    `json:"unit"`
	Origin        string    `json:"origin"`
	ObservedAt    string    `json:"observedAt"`
	Seed          *int64    `json:"seed,omitempty"`
	Values        []float64 `json:"values"`
}

// NewDatasetFile формує структуру набору даних із перевіреними метаданими та сирими значеннями без округлення.
func NewDatasetFile(subject string, values []float64, observedAt time.Time, hasSeed bool, seed int64) DatasetFile {
	copied := make([]float64, len(values))
	copy(copied, values)

	var seedPtr *int64
	if hasSeed {
		seedCopy := seed
		seedPtr = &seedCopy
	}

	return DatasetFile{
		SchemaVersion: CurrentSchemaVersion,
		Variant:       ExpectedVariant,
		Subject:       strings.TrimSpace(subject),
		Unit:          DefaultUnit,
		Origin:        ExpectedOrigin,
		ObservedAt:    observedAt.Format(time.RFC3339),
		Seed:          seedPtr,
		Values:        copied,
	}
}

// MarshalDataset серіалізує набір даних у форматований JSON у пам'яті.
func MarshalDataset(ds DatasetFile) ([]byte, error) {
	data, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("серіалізація JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// LoadDataset читає один JSON-документ із обмеженням 1 MiB, забороняє невідомі поля та зайві дані в кінці.
func LoadDataset(r io.Reader) (DatasetFile, error) {
	var ds DatasetFile

	raw, err := io.ReadAll(io.LimitReader(r, MaxInputBytes+1))
	if err != nil {
		return ds, fmt.Errorf("читання даних: %w", err)
	}
	if len(raw) > MaxInputBytes {
		return ds, fmt.Errorf("розмір вхідного файлу перевищує межу 1 MiB (%d байтів)", MaxInputBytes)
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&ds); err != nil {
		return ds, fmt.Errorf("декодування JSON: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return ds, errors.New("після основного JSON-документа дозволено лише пробіли, а не другий документ чи сторонній текст")
	}

	return ds, nil
}

// ValidateAndAnalyze перевіряє предметні обмеження завантаженого набору та виконує повторний аналіз через пакет analyzer.
func ValidateAndAnalyze(ds DatasetFile) (analyzer.QuoteSeries, analyzer.AnalysisReport, time.Time, error) {
	if ds.SchemaVersion != CurrentSchemaVersion {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, fmt.Errorf(
			"непідтримувана версія схеми JSON: %d (очікується %d)", ds.SchemaVersion, CurrentSchemaVersion,
		)
	}
	if ds.Variant != ExpectedVariant {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, fmt.Errorf(
			"невідповідний ідентифікатор варіанта: %q (очікується %q)", ds.Variant, ExpectedVariant,
		)
	}
	if strings.TrimSpace(ds.Unit) == "" {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, errors.New("відсутня або порожня одиниця вимірювання (unit)")
	}
	if ds.Origin != ExpectedOrigin {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, fmt.Errorf(
			"некоректне походження набору (origin): %q (очікується %q)", ds.Origin, ExpectedOrigin,
		)
	}
	if strings.TrimSpace(ds.ObservedAt) == "" {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, errors.New("відсутній час отримання набору (observedAt)")
	}
	observedTime, err := time.Parse(time.RFC3339, ds.ObservedAt)
	if err != nil {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, fmt.Errorf("некоректний формат часу observedAt (очікується RFC 3339): %w", err)
	}
	if ds.Values == nil {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, errors.New("відсутнє обов'язкове поле values")
	}

	series, err := analyzer.NewQuoteSeries(ds.Subject, ds.Values)
	if err != nil {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, err
	}

	report, err := series.Analyze()
	if err != nil {
		return analyzer.QuoteSeries{}, analyzer.AnalysisReport{}, time.Time{}, err
	}

	return series, report, observedTime, nil
}
