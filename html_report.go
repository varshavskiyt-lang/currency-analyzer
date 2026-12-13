package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"time"

	"github.com/varshavskiyt-lang/currency-analyzer/analyzer"
)

//go:embed report.tmpl.html
var embeddedReportTemplate string

// HTMLCategoryRow описує рядок таблиці категорій із поясненням правила класифікації.
type HTMLCategoryRow struct {
	Name  string
	Rule  string
	Count int
}

// HTMLRepeatRow описує рядок таблиці повторів.
type HTMLRepeatRow struct {
	Value     float64
	Frequency int
}

// HTMLQuoteRow описує рядок таблиці вихідних котирувань.
type HTMLQuoteRow struct {
	Position int
	Label    string
	Value    float64
}

// HTMLReportData містить усі перевірені дані для безпечної підстановки в HTML-шаблон.
type HTMLReportData struct {
	ReportTitle     string
	VariantName     string
	SchemaVersion   int
	Subject         string
	Unit            string
	Origin          string
	RunMode         string
	ObservedAt      string
	GeneratedAt     string
	SeedText        string
	Count           int
	Min             float64
	Max             float64
	Sum             float64
	Average         float64
	Categories      []HTMLCategoryRow
	HasRepeats      bool
	TotalDuplicates int
	Repeats         []HTMLRepeatRow
	Quotes          []HTMLQuoteRow
}

// BuildHTMLReportData формує структуру представлення зі спільних результатів аналізу.
func BuildHTMLReportData(ds DatasetFile, report analyzer.AnalysisReport, runMode string, generatedAt time.Time) HTMLReportData {
	seedText := "не задано (випадкова генерація)"
	if ds.Seed != nil {
		seedText = fmt.Sprintf("%d", *ds.Seed)
	}

	categoryRules := map[string]string{
		analyzer.CategoryLow:      "курс < 0.900",
		analyzer.CategoryBelowPar: "0.900 ≤ курс < 1.000",
		analyzer.CategoryAbovePar: "1.000 ≤ курс < 1.200",
		analyzer.CategoryHigh:     "курс ≥ 1.200",
	}

	categories := make([]HTMLCategoryRow, 0, len(report.Categories))
	for _, cat := range report.Categories {
		categories = append(categories, HTMLCategoryRow{
			Name:  cat.Name,
			Rule:  categoryRules[cat.Name],
			Count: cat.Count,
		})
	}

	repeats := make([]HTMLRepeatRow, 0, len(report.Repeated))
	for _, rep := range report.Repeated {
		repeats = append(repeats, HTMLRepeatRow{
			Value:     rep.Value,
			Frequency: rep.Frequency,
		})
	}

	quotes := make([]HTMLQuoteRow, 0, len(ds.Values))
	for i, val := range ds.Values {
		quotes = append(quotes, HTMLQuoteRow{
			Position: i + 1,
			Label:    fmt.Sprintf("%s #%d", ds.Subject, i+1),
			Value:    val,
		})
	}

	return HTMLReportData{
		ReportTitle:     "Аналіз валютної пари",
		VariantName:     ds.Variant,
		SchemaVersion:   ds.SchemaVersion,
		Subject:         ds.Subject,
		Unit:            ds.Unit,
		Origin:          ds.Origin,
		RunMode:         runMode,
		ObservedAt:      ds.ObservedAt,
		GeneratedAt:     generatedAt.UTC().Format(time.RFC3339),
		SeedText:        seedText,
		Count:           report.Count,
		Min:             report.Min,
		Max:             report.Max,
		Sum:             report.Sum,
		Average:         report.Average,
		Categories:      categories,
		HasRepeats:      len(repeats) > 0,
		TotalDuplicates: report.TotalDuplicates,
		Repeats:         repeats,
		Quotes:          quotes,
	}
}

// RenderHTMLReport виконує вбудований шаблон report.tmpl.html і повертає готовий HTML у пам'яті.
func RenderHTMLReport(data HTMLReportData) ([]byte, error) {
	return RenderHTMLReportFromSource(embeddedReportTemplate, data)
}

// RenderHTMLReportFromSource розбирає переданий текст шаблону із суворою перевіркою ключів
// і рендерить HTML у bytes.Buffer.
func RenderHTMLReportFromSource(source string, data HTMLReportData) ([]byte, error) {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, fmt.Errorf("розбір HTML-шаблону: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("виконання HTML-шаблону: %w", err)
	}

	return buf.Bytes(), nil
}
