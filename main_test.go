package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/varshavskiyt-lang/currency-analyzer/analyzer"
)

type mockGenerator struct {
	calls int
	rates []float64
	err   error
}

func (m *mockGenerator) Generate(count int, subject string) ([]float64, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	return append([]float64(nil), m.rates...), nil
}

func (m *mockGenerator) GenerateWithSeed(count int, subject string, seed int64) ([]float64, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	return append([]float64(nil), m.rates...), nil
}

// 1. Старий online-виклик без --mode зберігає поведінку ЛР № 3.
func TestLegacyOnlineWithoutMode(t *testing.T) {
	gen := &mockGenerator{
		rates: []float64{0.9800, 1.0800, 0.8200, 0.9740, 1.3400},
	}
	deps := appDeps{
		generator: gen,
		now:       func() time.Time { return time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC) },
	}

	var out, errOut bytes.Buffer
	code := runWithDeps([]string{"analyze", "--count", "5", "--subject", "EUR/USD", "--seed", "42"}, &out, &errOut, deps)
	if code != 0 {
		t.Fatalf("очікувався код 0, отримано %d; stderr: %s", code, errOut.String())
	}
	if gen.calls != 1 {
		t.Fatalf("очікувався 1 виклик генератора, отримано %d", gen.calls)
	}
	if !strings.Contains(out.String(), "=== Аналіз валютної пари EUR/USD ===") {
		t.Fatalf("неочікуваний вивід: %s", out.String())
	}
}

// 2. Збереження у online та повторний аналіз у offline без виклику генератора.
func TestOnlineSaveAndOfflineRoundTrip(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "saved.json")
	htmlPath := filepath.Join(dir, "report.html")

	fixedRates := []float64{0.851234, 0.950000, 1.050000, 1.250000, 0.950000}
	observedTime := time.Date(2026, 10, 12, 9, 30, 0, 0, time.UTC)
	reportTime := time.Date(2026, 10, 12, 14, 45, 0, 0, time.UTC)

	onlineGen := &mockGenerator{rates: fixedRates}
	onlineDeps := appDeps{
		generator: onlineGen,
		now:       func() time.Time { return observedTime },
	}

	var outOnline, errOnline bytes.Buffer
	code := runWithDeps([]string{
		"analyze", "--mode", "online",
		"--count", "5",
		"--subject", "EUR/USD",
		"--seed", "777",
		"--save", jsonPath,
	}, &outOnline, &errOnline, onlineDeps)
	if code != 0 {
		t.Fatalf("online завершився з кодом %d: %s", code, errOnline.String())
	}
	if onlineGen.calls != 1 {
		t.Fatalf("у online генератор мав викликатися 1 раз, отримано %d", onlineGen.calls)
	}

	rawJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("не вдалося прочитати збережений JSON: %v", err)
	}
	var saved analyzer.DatasetFile
	if err := json.Unmarshal(rawJSON, &saved); err != nil {
		t.Fatalf("некоректний збережений JSON: %v", err)
	}
	if saved.Values[0] != 0.851234 {
		t.Fatalf("сире значення мало зберегтися без округлення, отримано %v", saved.Values[0])
	}

	// Офлайн-запуск із лічильником викликів генератора та іншим часом формування звіту.
	offlineGen := &mockGenerator{rates: []float64{9.99, 9.99, 9.99, 9.99, 9.99}}
	offlineDeps := appDeps{
		generator: offlineGen,
		now:       func() time.Time { return reportTime },
	}

	var outOffline, errOffline bytes.Buffer
	code = runWithDeps([]string{
		"analyze", "--mode", "offline",
		"--input", jsonPath,
		"--report", htmlPath,
	}, &outOffline, &errOffline, offlineDeps)
	if code != 0 {
		t.Fatalf("offline завершився з кодом %d: %s", code, errOffline.String())
	}
	if offlineGen.calls != 0 {
		t.Fatalf("у режимі offline генератор не повинен викликатися, але calls = %d", offlineGen.calls)
	}

	// Порівнюємо ключові результати аналізу між online та offline.
	for _, expectedLine := range []string{
		"Мінімум: 0.851",
		"Максимум: 1.250",
		"Сума: 5.051",
		"Середнє: 1.010",
		"Кількість повторів: 1",
		"Курс 0.950 — 2 раз(и)",
	} {
		if !strings.Contains(outOnline.String(), expectedLine) || !strings.Contains(outOffline.String(), expectedLine) {
			t.Fatalf("рядок %q відсутній у виводі online або offline", expectedLine)
		}
	}
	htmlBytes, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatalf("не вдалося прочитати HTML-звіт: %v", err)
	}
	htmlStr := string(htmlBytes)
	if !strings.Contains(htmlStr, "2026-10-12T09:30:00Z") {
		t.Fatal("у HTML-звіті має зберігатися первинний observedAt")
	}
	if !strings.Contains(htmlStr, "2026-10-12T14:45:00Z") {
		t.Fatal("у HTML-звіті має відображатися новий час формування generatedAt")
	}
}

// 3. Межі кількості: 5 і 100 приймаються, 4 і 101 відхиляються.
func TestCountBoundaries(t *testing.T) {
	makeRates := func(n int) []float64 {
		res := make([]float64, n)
		for i := range res {
			res[i] = 1.05
		}
		return res
	}

	for _, invalid := range []string{"4", "101"} {
		var out, errOut bytes.Buffer
		code := runWithDeps([]string{"analyze", "--count", invalid, "--subject", "EUR/USD"}, &out, &errOut, appDeps{
			generator: &mockGenerator{rates: makeRates(5)},
			now:       time.Now,
		})
		if code != 2 {
			t.Fatalf("для count=%s очікувався код 2, отримано %d", invalid, code)
		}
	}

	for _, validCount := range []int{5, 100} {
		var out, errOut bytes.Buffer
		code := runWithDeps([]string{
			"analyze", "--count", fmt.Sprintf("%d", validCount), "--subject", "EUR/USD",
		}, &out, &errOut, appDeps{
			generator: &mockGenerator{rates: makeRates(validCount)},
			now:       time.Now,
		})
		if code != 0 {
			t.Fatalf("для count=%d очікувався код 0, отримано %d (%s)", validCount, code, errOut.String())
		}
	}
}

// 4. Режим offline без --input читає типовий dataset.json у поточному каталозі та не викликає генератор.
func TestOfflineDefaultDatasetPath(t *testing.T) {
	dir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	ds := analyzer.NewDatasetFile("GBP/USD", []float64{1.21, 1.22, 1.23, 1.24, 1.25}, time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC), false, 0)
	raw, err := analyzer.MarshalDataset(ds)
	if err != nil {
		t.Fatal(err)
	}
	if err := analyzer.WriteNewFile("dataset.json", raw); err != nil {
		t.Fatal(err)
	}

	gen := &mockGenerator{}
	var out, errOut bytes.Buffer
	code := runWithDeps([]string{"analyze", "--mode", "offline"}, &out, &errOut, appDeps{
		generator: gen,
		now:       time.Now,
	})
	if code != 0 {
		t.Fatalf("очікувався код 0 при читанні типового dataset.json, отримано %d: %s", code, errOut.String())
	}
	if gen.calls != 0 {
		t.Fatalf("генератор не мав викликатися, calls=%d", gen.calls)
	}
}

// 5. Відсутній файл або каталог замість файлу -> помилка з кодом 1.
func TestOfflineMissingFileOrDirectory(t *testing.T) {
	dir := t.TempDir()

	var out, errOut bytes.Buffer
	code := run([]string{"analyze", "--mode", "offline", "--input", filepath.Join(dir, "absent.json")}, &out, &errOut)
	if code != 1 {
		t.Fatalf("для відсутнього файлу очікувався код 1, отримано %d", code)
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"analyze", "--mode", "offline", "--input", dir}, &out, &errOut)
	if code != 1 {
		t.Fatalf("для каталогу замість файлу очікувався код 1, отримано %d", code)
	}
}

// 6, 7, 8. Порожній файл, зламаний JSON, зайве поле, другий документ, чужа схема, > 1 MiB.
func TestInvalidJSONAndValidation(t *testing.T) {
	validDS := analyzer.NewDatasetFile("EUR/USD", []float64{0.91, 0.92, 0.93, 0.94, 0.95}, time.Date(2026, 10, 5, 8, 0, 0, 0, time.UTC), false, 0)
	validBytes, err := analyzer.MarshalDataset(validDS)
	if err != nil {
		t.Fatal(err)
	}
	validStr := string(validBytes)

	cases := map[string]string{
		"empty":           "",
		"broken":          "{",
		"null":            "null",
		"unknown_field":   strings.Replace(validStr, "\"variant\":", "\"extra\": 123, \"variant\":", 1),
		"second_document": validStr + "\n{}",
		"trailing_text":   validStr + "\nзайвий текст",
		"wrong_version":   strings.Replace(validStr, "\"schemaVersion\": 1", "\"schemaVersion\": 99", 1),
		"wrong_variant":   strings.Replace(validStr, "\"currency-analyzer\"", "\"other-app\"", 1),
		"bad_timestamp":   strings.Replace(validStr, "\"2026-10-05T08:00:00Z\"", "\"05.10.2026\"", 1),
		"negative_rate":   strings.Replace(validStr, "0.91", "-0.91", 1),
		"too_few_values":  strings.Replace(validStr, "0.95", "", 1),
		"over_1mib":       strings.Repeat(" ", analyzer.MaxInputBytes+10),
	}

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ds, err := analyzer.LoadDataset(strings.NewReader(raw))
			if err == nil {
				_, _, _, err = analyzer.ValidateAndAnalyze(ds)
			}
			if err == nil {
				t.Fatalf("випадок %q мав бути відхилений, але пройшов без помилки", name)
			}
		})
	}
}

// 9. Несумісні прапорці, порожній шлях, невідомий режим -> код 2 без створення файлів.
func TestCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	saveFile := filepath.Join(dir, "should_not_exist.json")

	badArgs := [][]string{
		{"analyze", "--mode", "unknown", "--count", "5", "--subject", "EUR/USD"},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--input", "dataset.json", "--save", saveFile},
		{"analyze", "--mode", "offline", "--count", "5"},
		{"analyze", "--mode", "offline", "--subject", "EUR/USD"},
		{"analyze", "--mode", "offline", "--seed", "10"},
		{"analyze", "--mode", "offline", "--save", saveFile},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save", ""},
		{"analyze", "--mode", "offline", "--input", ""},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save", saveFile, "--report", saveFile},
	}

	for _, args := range badArgs {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		if code != 2 {
			t.Fatalf("для аргументів %v очікувався код 2, отримано %d", args, code)
		}
		if _, err := os.Stat(saveFile); !os.IsNotExist(err) {
			t.Fatalf("файл %s не мав створюватися при помилці CLI", saveFile)
		}
	}
}

// 10, 11. Заборона перезапису наявного файлу та відмова при відсутньому батьківському каталозі.
func TestNoOverwriteAndMissingParentDirectory(t *testing.T) {
	dir := t.TempDir()
	existingReport := filepath.Join(dir, "existing.html")
	if err := analyzer.WriteNewFile(existingReport, []byte("попередній вміст")); err != nil {
		t.Fatal(err)
	}

	deps := appDeps{
		generator: &mockGenerator{rates: []float64{0.9, 1.0, 1.1, 1.2, 1.3}},
		now:       time.Now,
	}

	var out, errOut bytes.Buffer
	code := runWithDeps([]string{
		"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--report", existingReport,
	}, &out, &errOut, deps)
	if code != 1 {
		t.Fatalf("очікувався код 1 при спробі перезапису, отримано %d", code)
	}

	content, err := os.ReadFile(existingReport)
	if err != nil || string(content) != "попередній вміст" {
		t.Fatalf("наявний файл було пошкоджено: %q, err=%v", string(content), err)
	}

	// Відсутній батьківський каталог виходу.
	missingDirReport := filepath.Join(dir, "nonexistent_subdir", "report.html")
	out.Reset()
	errOut.Reset()
	code = runWithDeps([]string{
		"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--report", missingDirReport,
	}, &out, &errOut, deps)
	if code != 1 {
		t.Fatalf("очікувався код 1 при відсутньому каталозі, отримано %d", code)
	}
	if strings.Contains(out.String(), "HTML-звіт сформовано") {
		t.Fatal("не повинно бути повідомлення про успіх при помилці запису")
	}
}

// 12. Пошкоджений шаблон або невідоме поле шаблону -> помилка рендерингу, неповний файл не створюється.
func TestBrokenTemplateNoPartialOutput(t *testing.T) {
	ds := analyzer.NewDatasetFile("EUR/USD", []float64{0.91, 0.92, 0.93, 0.94, 0.95}, time.Now().UTC(), false, 0)
	_, report, _, err := analyzer.ValidateAndAnalyze(ds)
	if err != nil {
		t.Fatal(err)
	}
	data := analyzer.BuildHTMLReportData(ds, report, modeOffline, time.Now().UTC())

	for _, badTemplate := range []string{"{{", "<html>{{.NonExistentField}}</html>"} {
		htmlBytes, renderErr := analyzer.RenderHTMLReportFromSource(badTemplate, data)
		if renderErr == nil {
			t.Fatalf("пошкоджений шаблон %q мав повернути помилку", badTemplate)
		}
		if htmlBytes != nil {
			t.Fatal("при помилці рендерингу не повинні повертатися байти HTML")
		}
	}
}

// 13. JSON збережено, але шлях HTML недоступний -> код 1 і повідомлення про вже створений JSON.
func TestJSONSavedButHTMLFailed(t *testing.T) {
	dir := t.TempDir()
	saveJSON := filepath.Join(dir, "ok.json")
	badHTML := filepath.Join(dir, "missing_folder", "fail.html")

	deps := appDeps{
		generator: &mockGenerator{rates: []float64{0.91, 0.92, 0.93, 0.94, 0.95}},
		now:       time.Now,
	}

	var out, errOut bytes.Buffer
	code := runWithDeps([]string{
		"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD",
		"--save", saveJSON, "--report", badHTML,
	}, &out, &errOut, deps)
	if code != 1 {
		t.Fatalf("очікувався код 1, отримано %d", code)
	}
	if _, err := os.Stat(saveJSON); err != nil {
		t.Fatalf("JSON-файл мав бути збережений першим: %v", err)
	}
	if !strings.Contains(errOut.String(), "уже збережено") {
		t.Fatalf("stderr має явно повідомити про вже збережений JSON, отримано: %s", errOut.String())
	}
}

// 14, 15. Немає повторів, нульова категорія, довга назва та контекстне HTML-екранування (захист від XSS).
func TestHTMLCompletenessAndXSSEscaping(t *testing.T) {
	maliciousSubject := "EUR/USD <script>document.title='НЕБЕЗПЕЧНО'</script> <b>Тест</b> & \"дані\""
	// Усі 5 значень унікальні, категорія "Високий" (>= 1.200) має 0 елементів.
	uniqueRates := []float64{0.85, 0.92, 0.98, 1.05, 1.15}
	ds := analyzer.NewDatasetFile(maliciousSubject, uniqueRates, time.Date(2026, 10, 15, 11, 0, 0, 0, time.UTC), false, 0)

	_, report, _, err := analyzer.ValidateAndAnalyze(ds)
	if err != nil {
		t.Fatalf("валідація мала прийняти коректний набір: %v", err)
	}

	htmlData := analyzer.BuildHTMLReportData(ds, report, modeOffline, time.Date(2026, 10, 15, 11, 5, 0, 0, time.UTC))
	htmlBytes, err := analyzer.RenderHTMLReport(htmlData)
	if err != nil {
		t.Fatalf("помилка рендерингу шаблону: %v", err)
	}
	htmlStr := string(htmlBytes)

	// Перевірка відсутності повторів у тексті звіту.
	if !strings.Contains(htmlStr, "Повторів у наборі не виявлено") {
		t.Fatal("звіт має явно повідомляти про відсутність повторів")
	}

	// Перевірка наявності нульової категорії.
	if !strings.Contains(htmlStr, analyzer.CategoryHigh) {
		t.Fatal("у звіті мають відображатися всі категорії, включно з нульовими")
	}

	// Перевірка контекстного екранування недовіреного тексту.
	if strings.Contains(htmlStr, "<script>document.title") {
		t.Fatal("небезпечний тег <script> не був екранований у HTML")
	}
	for _, escaped := range []string{
		"&lt;script&gt;",
		"&lt;b&gt;Тест&lt;/b&gt;",
		"&amp;",
		"&#34;дані&#34;",
	} {
		if !strings.Contains(htmlStr, escaped) {
			t.Fatalf("очікувався екранований фрагмент %q у HTML", escaped)
		}
	}
}
