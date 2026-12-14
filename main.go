package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
	"github.com/varshavskiyt-lang/currency-analyzer/analyzer"
)

const (
	appName    = "currency-analyzer"
	appVersion = "0.4.0"

	modeOnline       = "online"
	modeOffline      = "offline"
	defaultInputPath = "dataset.json"
)

// QuoteGenerator описує джерело генерації котирувань для режиму online.
type QuoteGenerator interface {
	Generate(count int, subject string) ([]float64, error)
	GenerateWithSeed(count int, subject string, seed int64) ([]float64, error)
}

type labExchangeGenerator struct{}

func (labExchangeGenerator) Generate(count int, subject string) ([]float64, error) {
	return exchange.Generate(count, subject)
}

func (labExchangeGenerator) GenerateWithSeed(count int, subject string, seed int64) ([]float64, error) {
	return exchange.GenerateWithSeed(count, subject, seed)
}

// appDeps дозволяє підміняти генератор і годинник у тестах.
type appDeps struct {
	generator QuoteGenerator
	now       func() time.Time
}

func defaultDeps() appDeps {
	return appDeps{
		generator: labExchangeGenerator{},
		now:       time.Now,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithDeps(args, stdout, stderr, defaultDeps())
}

func runWithDeps(args []string, stdout, stderr io.Writer, deps appDeps) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Помилка: не вказано підкоманду. Доступні команди: analyze, help, version.")
		fmt.Fprintf(stderr, "Використайте '%s help' для перегляду довідки.\n", appName)
		return 2
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "%s version %s\n", appName, appVersion)
		return 0
	case "compare":
		return runCompare(args[1:], stdout, stderr)
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr, deps)
	default:
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q. Використайте '%s help' для довідки.\n", args[0], appName)
		return 2
	}
}

func runAnalyze(args []string, stdout, stderr io.Writer, deps appDeps) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)

	mode := fs.String("mode", modeOnline, "Режим роботи: online або offline (типово online)")
	count := fs.Int("count", 0, "Кількість значень для генерації від 5 до 100 (лише для online)")
	subject := fs.String("subject", "", "Валютна пара для аналізу, наприклад EUR/USD (лише для online)")
	seedRaw := fs.String("seed", "", "Необов'язкове зерно генератора int64 (лише для online)")
	savePath := fs.String("save", "", "Шлях нового JSON-файлу для збереження набору (лише для online)")
	inputPath := fs.String("input", defaultInputPath, "Шлях вхідного JSON-файлу (лише для offline, типово dataset.json)")
	reportPath := fs.String("report", "", "Шлях нового HTML-файлу звіту")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printAnalyzeUsage(stdout)
			return 0
		}
		return 2
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "Помилка: неочікувані позиційні аргументи: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	// Фіксуємо, які саме прапорці користувач передав явно.
	passed := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		passed[f.Name] = true
	})

	trimmedMode := strings.TrimSpace(*mode)
	if trimmedMode != modeOnline && trimmedMode != modeOffline {
		fmt.Fprintf(stderr, "Помилка: невідомий режим --mode %q (дозволено лише online або offline).\n", *mode)
		return 2
	}

	// Перевірка порожніх явно переданих шляхів.
	if passed["save"] && strings.TrimSpace(*savePath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --save не може мати порожній шлях.")
		return 2
	}
	if passed["input"] && strings.TrimSpace(*inputPath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --input не може мати порожній шлях.")
		return 2
	}
	if passed["report"] && strings.TrimSpace(*reportPath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --report не може мати порожній шлях.")
		return 2
	}

	cleanSave := strings.TrimSpace(*savePath)
	cleanInput := strings.TrimSpace(*inputPath)
	cleanReport := strings.TrimSpace(*reportPath)

	if trimmedMode == modeOnline {
		return executeOnlineMode(
			passed, *count, *subject, *seedRaw, cleanSave, cleanReport, stdout, stderr, deps,
		)
	}

	return executeOfflineMode(
		passed, cleanInput, cleanReport, stdout, stderr, deps,
	)
}

func executeOnlineMode(
	passed map[string]bool,
	count int,
	rawSubject string,
	rawSeed string,
	savePath string,
	reportPath string,
	stdout, stderr io.Writer,
	deps appDeps,
) int {
	if passed["input"] {
		fmt.Fprintln(stderr, "Помилка: прапорець --input заборонений у режимі online.")
		return 2
	}

	if savePath != "" && reportPath != "" && sameFilePath(savePath, reportPath) {
		fmt.Fprintln(stderr, "Помилка: шляхи --save та --report не можуть вказувати на один і той самий файл.")
		return 2
	}

	trimmedSubject := strings.TrimSpace(rawSubject)
	if trimmedSubject == "" {
		fmt.Fprintln(stderr, "Помилка: обов'язковий параметр --subject не задано або він порожній.")
		return 2
	}
	if utf8.RuneCountInString(trimmedSubject) > analyzer.MaxSubjectLength {
		fmt.Fprintf(stderr, "Помилка: довжина --subject не може перевищувати %d символів.\n", analyzer.MaxSubjectLength)
		return 2
	}

	if count < analyzer.MinRatesCount || count > analyzer.MaxRatesCount {
		fmt.Fprintf(stderr, "Помилка: параметр --count має бути від %d до %d (отримано %d).\n", analyzer.MinRatesCount, analyzer.MaxRatesCount, count)
		return 2
	}

	var (
		seed    int64
		hasSeed bool
	)
	trimmedSeed := strings.TrimSpace(rawSeed)
	if passed["seed"] {
		if trimmedSeed == "" {
			fmt.Fprintln(stderr, "Помилка: прапорець --seed не може бути порожнім.")
			return 2
		}
		parsedSeed, err := strconv.ParseInt(trimmedSeed, 10, 64)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка: параметр --seed має бути цілим числом int64 (отримано %q).\n", trimmedSeed)
			return 2
		}
		seed = parsedSeed
		hasSeed = true
	}

	var (
		rates []float64
		err   error
	)
	if hasSeed {
		rates, err = deps.generator.GenerateWithSeed(count, trimmedSubject, seed)
	} else {
		rates, err = deps.generator.Generate(count, trimmedSubject)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Помилка генерації котирувань: %v\n", err)
		return 1
	}

	observedAt := deps.now().UTC()
	ds := analyzer.NewDatasetFile(trimmedSubject, rates, observedAt, hasSeed, seed)

	_, report, _, err := analyzer.ValidateAndAnalyze(ds)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка валідації або аналізу: %v\n", err)
		return 1
	}

	var (
		jsonBytes []byte
		htmlBytes []byte
	)
	if savePath != "" {
		jsonBytes, err = analyzer.MarshalDataset(ds)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки JSON: %v\n", err)
			return 1
		}
	}
	if reportPath != "" {
		htmlData := analyzer.BuildHTMLReportData(ds, report, modeOnline, deps.now())
		htmlBytes, err = analyzer.RenderHTMLReport(htmlData)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки HTML-звіту: %v\n", err)
			return 1
		}
	}

	if err := analyzer.SaveOutputs(savePath, reportPath, jsonBytes, htmlBytes); err != nil {
		fmt.Fprintf(stderr, "Помилка збереження файлів: %v\n", err)
		return 1
	}

	printReport(stdout, report, ds.Values, hasSeed, seed)
	if savePath != "" {
		fmt.Fprintf(stdout, "\nНабір даних збережено у JSON: %s\n", savePath)
	}
	if reportPath != "" {
		fmt.Fprintf(stdout, "HTML-звіт сформовано: %s\n", reportPath)
	}
	return 0
}

func executeOfflineMode(
	passed map[string]bool,
	inputPath string,
	reportPath string,
	stdout, stderr io.Writer,
	deps appDeps,
) int {
	for _, forbidden := range []string{"count", "subject", "seed", "save"} {
		if passed[forbidden] {
			fmt.Fprintf(stderr, "Помилка: прапорець --%s заборонений у режимі offline.\n", forbidden)
			return 2
		}
	}
	if reportPath != "" && sameFilePath(inputPath, reportPath) {
		fmt.Fprintln(stderr, "Помилка: вхідний файл --input та вихідний звіт --report не можуть збігатися.")
		return 2
	}

	f, err := os.Open(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка відкриття вхідного файлу %q: %v\n", inputPath, err)
		return 1
	}

	ds, readErr := analyzer.LoadDataset(f)
	if err := errors.Join(readErr, f.Close()); err != nil {
		fmt.Fprintf(stderr, "Помилка читання JSON-набору: %v\n", err)
		return 1
	}

	_, report, _, err := analyzer.ValidateAndAnalyze(ds)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка перевірки або аналізу даних із файлу: %v\n", err)
		return 1
	}

	var htmlBytes []byte
	if reportPath != "" {
		htmlData := analyzer.BuildHTMLReportData(ds, report, modeOffline, deps.now())
		htmlBytes, err = analyzer.RenderHTMLReport(htmlData)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки HTML-звіту: %v\n", err)
			return 1
		}
		if err := analyzer.SaveOutputs("", reportPath, nil, htmlBytes); err != nil {
			fmt.Fprintf(stderr, "Помилка збереження HTML-звіту: %v\n", err)
			return 1
		}
	}

	var (
		seed    int64
		hasSeed bool
	)
	if ds.Seed != nil {
		seed = *ds.Seed
		hasSeed = true
	}

	printReport(stdout, report, ds.Values, hasSeed, seed)
	if reportPath != "" {
		fmt.Fprintf(stdout, "\nHTML-звіт сформовано: %s\n", reportPath)
	}
	return 0
}

func sameFilePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

func printReport(w io.Writer, report analyzer.AnalysisReport, rates []float64, hasSeed bool, seed int64) {
	fmt.Fprintf(w, "=== Аналіз валютної пари %s ===\n", report.Pair)
	if hasSeed {
		fmt.Fprintf(w, "Кількість котирувань: %d (seed: %d)\n", report.Count, seed)
	} else {
		fmt.Fprintf(w, "Кількість котирувань: %d (випадкова генерація)\n", report.Count)
	}
	items := buildQuoteItems(fmt.Sprint(report.Pair), rates)
	fmt.Fprintln(w, "Згенеровані значення:")
	for _, item := range items {
		fmt.Fprintln(w, "  ", formatQuoteItem(item))
	}
	fmt.Fprintf(w, "Мінімум: %.3f\n", report.Min)
	fmt.Fprintf(w, "Максимум: %.3f\n", report.Max)
	fmt.Fprintf(w, "Сума: %.3f\n", report.Sum)
	fmt.Fprintf(w, "Середнє: %.3f\n\n", report.Average)

	fmt.Fprintln(w, "Категорії:")
	for _, cat := range report.Categories {
		fmt.Fprintf(w, "  %s: %d\n", cat.Name, cat.Count)
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, "Кількість повторів: %d\n", report.TotalDuplicates)
	if len(report.Repeated) > 0 {
		for _, rep := range report.Repeated {
			fmt.Fprintf(w, "  Курс %.3f — %d раз(и)\n", rep.Value, rep.Frequency)
		}
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, "Динаміка котирувань: [%s]\n", strings.Join(report.Trends, " "))
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, "%s — CLI-утиліта для аналізу серій валютних котирувань у режимах online та offline.\n\n", appName)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintf(w, "  %s <підкоманда> [прапорці]\n\n", appName)
	fmt.Fprintln(w, "Підкоманди:")
	fmt.Fprintln(w, "  analyze   Згенерувати або завантажити з JSON серію котирувань, виконати аналіз і сформувати HTML-звіт")
	fmt.Fprintln(w, "  help      Показати цю довідку")
	fmt.Fprintln(w, "  version   Показати версію програми")
	fmt.Fprintln(w, "\nПриклади:")
	fmt.Fprintf(w, "  %s analyze --count 10 --subject \"EUR/USD\" --seed 42\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode online --count 10 --subject \"EUR/USD\" --seed 42 --save dataset.json\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode offline --input dataset.json --report report.html\n", appName)
}

func printAnalyzeUsage(w io.Writer) {
	fmt.Fprintf(w, "Використання:\n  %s analyze [--mode online|offline] [прапорці]\n\n", appName)
	fmt.Fprintln(w, "Прапорці:")
	fmt.Fprintln(w, "  --mode      Режим роботи: online (типово) або offline")
	fmt.Fprintln(w, "  --count     Кількість значень для генерації від 5 до 100 (обов'язковий у online)")
	fmt.Fprintln(w, "  --subject   Назва валютної пари, наприклад EUR/USD (обов'язковий у online)")
	fmt.Fprintln(w, "  --seed      Ціле число int64 для відтворюваної генерації (необов'язковий у online)")
	fmt.Fprintln(w, "  --save      Шлях нового JSON-файлу для збереження набору; перезапис заборонено (online)")
	fmt.Fprintln(w, "  --input     Шлях вхідного JSON-файлу; типово dataset.json (offline)")
	fmt.Fprintln(w, "  --report    Шлях нового HTML-файлу звіту; перезапис заборонено (online та offline)")
}

// QuoteItem зберігає назву елемента з номером та числове значення курсу.
type QuoteItem struct {
	Name string
	Rate float64
}

// buildQuoteItems перетворює зріз числових курсів у зріз структур QuoteItem.
func buildQuoteItems(subject string, values []float64) []QuoteItem {
	items := make([]QuoteItem, 0, len(values))
	for i, val := range values {
		items = append(items, QuoteItem{
			Name: fmt.Sprintf("%s #%d", subject, i+1),
			Rate: val,
		})
	}
	return items
}

// formatQuoteItem форматує один об'єкт QuoteItem у рядок вигляду "EUR/USD #1: 0.9800".
func formatQuoteItem(item QuoteItem) string {
	return fmt.Sprintf("%s: %.4f", item.Name, item.Rate)
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	var fs = flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var firstPath = fs.String("first", "", "first JSON")
	var secondPath = fs.String("second", "", "second JSON")
	var outputPath = fs.String("output", "", "output JSON")
	var err = fs.Parse(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, "Usage: currency-analyzer compare --first <a.json> --second <b.json> --output <out.json>")
			return 0
		}
		return 2
	}
	var p1 = strings.TrimSpace(*firstPath)
	var p2 = strings.TrimSpace(*secondPath)
	var pOut = strings.TrimSpace(*outputPath)
	if fs.NArg() > 0 {
		fmt.Fprintln(stderr, "Error: unexpected args")
		return 2
	}
	if p1 == "" {
		fmt.Fprintln(stderr, "Error: --first required")
		return 2
	}
	if p2 == "" {
		fmt.Fprintln(stderr, "Error: --second required")
		return 2
	}
	if pOut == "" {
		fmt.Fprintln(stderr, "Error: --output required")
		return 2
	}
	var f1 *os.File
	f1, err = os.Open(p1)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer f1.Close()
	var ds1 analyzer.DatasetFile
	ds1, err = analyzer.LoadDataset(f1)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	var f2 *os.File
	f2, err = os.Open(p2)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer f2.Close()
	var ds2 analyzer.DatasetFile
	ds2, err = analyzer.LoadDataset(f2)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	var rep analyzer.ComparisonReport
	rep, err = analyzer.CompareDatasets(ds1, ds2, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	var outBytes []byte
	outBytes, err = analyzer.MarshalComparison(rep)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	err = analyzer.WriteNewFile(pOut, outBytes)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Compared %d pairs (%s vs %s): greater=%d, less=%d, equal=%d -> %s\n", rep.ComparedCount, rep.FirstSubject, rep.SecondSubject, rep.Summary.GreaterCount, rep.Summary.LessCount, rep.Summary.EqualCount, pOut)
	return 0
}
