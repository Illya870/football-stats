package analyzer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/compilyator/VNTU_Golang/labs/Lab2Data/footballgoals"
)

const maxJSONBytes = 1 << 20

type Dataset struct {
	SchemaVersion int    `json:"schemaVersion"`
	Variant       int    `json:"variant"`
	Subject       string `json:"subject"`
	Source        string `json:"source"`
	CollectedAt   string `json:"collectedAt"`
	Seed          int64  `json:"seed"`
	Values        []int  `json:"values"`
}

type AnalysisResult struct {
	Sum         int
	Min         int
	Max         int
	Avg         float64
	Frequencies map[int]int
}

type ReportData struct {
	Title       string
	Mode        string
	Source      string
	Subject     string
	CollectedAt string
	GeneratedAt string
	Result      AnalysisResult
	Values      []int
}

type FrequencyEntry struct {
	Goal  int `json:"goal"`
	Count int `json:"count"`
}

type FrequencyReport struct {
	Competition string           `json:"competition"`
	Frequencies []FrequencyEntry `json:"frequencies"`
}

func Validate(count int, competition string) (string, error) {
	competition = strings.TrimSpace(competition)
	if count < 5 || count > 100 {
		return "", errors.New("count має бути в межах 5..100")
	}
	if competition == "" || len(competition) > 100 {
		return "", errors.New("competition має містити 1..100 байтів")
	}
	return competition, nil
}

func CountFrequencies(values []int) map[int]int {
	freq := make(map[int]int)
	for _, v := range values {
		freq[v]++
	}
	return freq
}

func AnalyzeSlice(values []int) (AnalysisResult, error) {
	if len(values) < 5 || len(values) > 100 {
		return AnalysisResult{}, errors.New("кількість значень має бути в межах 5..100")
	}

	sum := 0
	minVal := values[0]
	maxVal := values[0]
	for _, v := range values {
		if v < 0 || v > 10000 {
			return AnalysisResult{}, errors.New("значення має бути в межах 0..10000")
		}
		sum += v
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}

	return AnalysisResult{
		Sum:         sum,
		Min:         minVal,
		Max:         maxVal,
		Avg:         float64(sum) / float64(len(values)),
		Frequencies: CountFrequencies(values),
	}, nil
}

func ParseCalculationNumbers(input string) ([]int, error) {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return nil, nil
	}

	out := make([]int, 0, len(parts))
	for _, s := range parts {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil, fmt.Errorf("некоректне число у calculation: %q", s)
		}
		out = append(out, n)
	}
	return out, nil
}

func GenerateValues(count int, subject string, useSeed bool, seed int64) ([]int, error) {
	if useSeed {
		return footballgoals.GenerateWithSeed(count, subject, seed)
	}
	return footballgoals.Generate(count, subject)
}

func SaveDataset(path string, ds Dataset) error {
	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeNewFile(path, raw)
}

func LoadDataset(path string) (Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return Dataset{}, fmt.Errorf("не вдалося відкрити файл: %w", err)
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxJSONBytes+1))
	if err != nil {
		return Dataset{}, fmt.Errorf("помилка читання файлу: %w", err)
	}
	if len(raw) > maxJSONBytes {
		return Dataset{}, errors.New("файл перевищує ліміт 1 МіБ")
	}

	var ds Dataset
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ds); err != nil {
		return Dataset{}, fmt.Errorf("помилка декодування JSON: %w", err)
	}

	var extra any
	if err := dec.Decode(&extra); err == nil {
		return Dataset{}, errors.New("знайдено другий JSON-документ")
	} else if !errors.Is(err, io.EOF) {
		return Dataset{}, errors.New("зайві дані після JSON-документа")
	}

	if ds.SchemaVersion != 1 || ds.Variant != 18 {
		return Dataset{}, errors.New("непідтримувана версія схеми або варіант")
	}
	if _, err := Validate(len(ds.Values), ds.Subject); err != nil {
		return Dataset{}, err
	}
	for _, v := range ds.Values {
		if v < 0 || v > 10000 {
			return Dataset{}, errors.New("значення має бути в межах 0..10000")
		}
	}
	if _, err := time.Parse(time.RFC3339, ds.CollectedAt); err != nil {
		return Dataset{}, errors.New("некоректний формат дати CollectedAt")
	}

	return ds, nil
}

func SaveFrequencyJSON(path, competition string, freq map[int]int) error {
	entries := make([]FrequencyEntry, 0, len(freq))
	for goal, count := range freq {
		entries = append(entries, FrequencyEntry{
			Goal:  goal,
			Count: count,
		})
	}

	report := FrequencyReport{
		Competition: competition,
		Frequencies: entries,
	}

	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeNewFile(path, raw)
}

func RenderHTMLReport(tmplPath, outPath string, data ReportData) error {
	src, err := os.ReadFile(tmplPath)
	if err != nil {
		return fmt.Errorf("не вдалося прочитати шаблон: %w", err)
	}

	tmpl, err := template.New("report").Option("missingkey=error").Parse(string(src))
	if err != nil {
		return fmt.Errorf("помилка розбору шаблону: %w", err)
	}

	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return fmt.Errorf("помилка формування звіту: %w", err)
	}

	return writeNewFile(outPath, out.Bytes())
}

func writeNewFile(path string, content []byte) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("порожній шлях до файлу")
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("не вдалося створити файл: %w", err)
	}

	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return fmt.Errorf("помилка запису у файл: %w", err)
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("помилка закриття файлу: %w", err)
	}

	return nil
}
