package analyzer

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// WriteNewFile створює новий файл із забороною перезапису наявного (O_CREATE|O_EXCL).
// Не створює відсутні батьківські каталоги та прибирає неповний файл у разі помилки запису.
func WriteNewFile(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("створення файлу %q: %w", path, err)
	}

	n, writeErr := f.Write(content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}

	if err := errors.Join(writeErr, f.Close()); err != nil {
		if cleanupErr := os.Remove(path); cleanupErr != nil {
			return fmt.Errorf("запис файлу %q (помилка видалення неповного файлу: %v): %w", path, cleanupErr, err)
		}
		return fmt.Errorf("запис файлу %q (неповний файл видалено): %w", path, err)
	}

	return nil
}

// SaveOutputs зберігає підготовлені в пам'яті JSON та/або HTML-файли у визначеному порядку (JSON першим).
// Якщо JSON збережено, а запис HTML не вдався, повертає помилку з явною вказівкою, що JSON уже створено.
func SaveOutputs(savePath, reportPath string, jsonBytes, htmlBytes []byte) error {
	if savePath != "" {
		if err := WriteNewFile(savePath, jsonBytes); err != nil {
			return err
		}
	}

	if reportPath != "" {
		if err := WriteNewFile(reportPath, htmlBytes); err != nil {
			if savePath != "" {
				return fmt.Errorf("JSON-набір %q уже збережено, але не вдалося створити HTML-звіт: %w", savePath, err)
			}
			return err
		}
	}

	return nil
}
