package cli

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"football-stats/analyzer"
)

func cli(args []string) {
	if len(args) < 1 {
		PrintHelp()
		os.Exit(2)
	}

	switch args[0] {
	case "help":
		PrintHelp()
	case "version":
		fmt.Println("football-stats v2.0.0")
	case "analyze":
		runAnalyze(args[1:])
	default:
		PrintHelp()
		os.Exit(2)
	}
}

func runAnalyze(args []string) {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	mode := fs.String("mode", "online", "Режим роботи: online або offline")
	count := fs.Int("count", 0, "Кількість значень (5..100)")
	competition := fs.String("competition", "", "Назва змагання/предмета")
	seed := fs.Int64("seed", 0, "Seed генератора (необов'язково)")
	savePath := fs.String("save", "", "Зберегти набір у JSON-файл")
	inputPath := fs.String("input", "dataset.json", "Вхідний JSON-файл (для offline)")
	reportPath := fs.String("report", "", "Зберегти HTML-звіт у файл")
	calculation := fs.String("calculation", "", "Числа через пробіл для частотного аналізу")
	exportFreqPath := fs.String("export-frequency", "", "Зберегти частоти у JSON-файл")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}

	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Зайві позиційні аргументи не підтримуються")
		os.Exit(2)
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	if (visited["save"] && strings.TrimSpace(*savePath) == "") ||
		(visited["input"] && strings.TrimSpace(*inputPath) == "") ||
		(visited["report"] && strings.TrimSpace(*reportPath) == "") ||
		(visited["export-frequency"] && strings.TrimSpace(*exportFreqPath) == "") {
		fmt.Fprintln(os.Stderr, "Шлях у прапорці не може бути порожнім")
		os.Exit(2)
	}

	paths := map[string]string{
		"--save":             *savePath,
		"--report":           *reportPath,
		"--export-frequency": *exportFreqPath,
	}
	for nameA, pathA := range paths {
		if pathA == "" {
			continue
		}
		for nameB, pathB := range paths {
			if nameA != nameB && pathB != "" && pathA == pathB {
				fmt.Fprintf(os.Stderr, "%s і %s не можуть вказувати на один файл\n", nameA, nameB)
				os.Exit(2)
			}
		}
	}

	var values []int
	var subject string
	var source string
	var collectedAt string

	switch *mode {
	case "online":
		if visited["input"] {
			fmt.Fprintln(os.Stderr, "--input не використовується в режимі online")
			os.Exit(2)
		}

		validSubj, err := analyzer.Validate(*count, *competition)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Помилка вхідних даних:", err)
			os.Exit(2)
		}

		vals, err := analyzer.GenerateValues(*count, validSubj, visited["seed"], *seed)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Помилка генератора:", err)
			os.Exit(1)
		}

		values = vals
		subject = validSubj
		source = "generator"
		collectedAt = time.Now().UTC().Format(time.RFC3339)

	case "offline":
		if visited["count"] || visited["competition"] || visited["seed"] || visited["save"] {
			fmt.Fprintln(os.Stderr, "--count, --competition, --seed, --save не використовуються в режимі offline")
			os.Exit(2)
		}

		ds, err := analyzer.LoadDataset(*inputPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Помилка завантаження JSON:", err)
			os.Exit(1)
		}

		values = ds.Values
		subject = ds.Subject
		source = ds.Source
		collectedAt = ds.CollectedAt
		*seed = ds.Seed

	default:
		fmt.Fprintln(os.Stderr, "Невідомий режим:", *mode)
		os.Exit(2)
	}

	res, err := analyzer.AnalyzeSlice(values)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Помилка аналізу:", err)
		os.Exit(1)
	}

	calcNums, err := analyzer.ParseCalculationNumbers(*calculation)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Помилка calculation:", err)
		os.Exit(2)
	}

	printAnalysis(values, res, calcNums)

	if *exportFreqPath != "" {
		if err := analyzer.SaveFrequencyJSON(*exportFreqPath, subject, res.Frequencies); err != nil {
			fmt.Fprintln(os.Stderr, "Помилка збереження частот у JSON:", err)
			os.Exit(1)
		}
		fmt.Println("Частоти збережено:", *exportFreqPath)
	}

	savedJSON := false
	if *savePath != "" {
		ds := analyzer.Dataset{
			SchemaVersion: 1,
			Variant:       18,
			Subject:       subject,
			Source:        source,
			CollectedAt:   collectedAt,
			Seed:          *seed,
			Values:        values,
		}
		if err := analyzer.SaveDataset(*savePath, ds); err != nil {
			fmt.Fprintln(os.Stderr, "Помилка збереження JSON:", err)
			os.Exit(1)
		}
		savedJSON = true
		fmt.Println("JSON збережено:", *savePath)
	}

	if *reportPath != "" {
		rep := analyzer.ReportData{
			Title:       "Звіт аналізатора даних",
			Mode:        *mode,
			Source:      source,
			Subject:     subject,
			CollectedAt: collectedAt,
			GeneratedAt: time.Now().UTC().Format(time.RFC3339),
			Result:      res,
			Values:      values,
		}
		if err := analyzer.RenderHTMLReport("report.tmpl.html", *reportPath, rep); err != nil {
			if savedJSON {
				fmt.Fprintf(os.Stderr, "JSON збережено у %q, але помилка створення HTML: %v\n", *savePath, err)
			} else {
				fmt.Fprintln(os.Stderr, "Помилка створення HTML:", err)
			}
			os.Exit(1)
		}
		fmt.Println("HTML-звіт створено:", *reportPath)
	}
}

func printSortedFrequencies(freq map[int]int, colorCode string) {
	keys := make([]int, 0, len(freq))
	for k := range freq {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	for _, k := range keys {
		fmt.Printf("\033[%smЗначення\033[0m %d \033[%smзустрічається\033[0m %d \033[%smраз(ів)\033[0m\n",
			colorCode, k, colorCode, freq[k], colorCode)
	}
}

func printAnalysis(values []int, res analyzer.AnalysisResult, calcNums []int) {
	fmt.Println("\033[1m\033[36mДані:\033[0m", values)
	fmt.Println("\033[1m\033[33mСума:\033[0m", "\033[33m", res.Sum, "\033[0m")
	fmt.Println("\033[1m\033[34mМінімум:\033[0m", "\033[34m", res.Min, "\033[0m")
	fmt.Println("\033[1m\033[32mМаксимум:\033[0m", "\033[32m", res.Max, "\033[0m")
	fmt.Printf("\033[1m\033[35mСереднє:\033[0m \033[35m%.2f\033[0m\n", res.Avg)

	fmt.Println("\033[1m\033[33mПовторювані значення (через карту):\033[0m")
	printSortedFrequencies(res.Frequencies, "36")

	if len(calcNums) > 0 {
		calcFreq := analyzer.CountFrequencies(calcNums)
		fmt.Println("\033[1m\033[32mЧастота --calculation:\033[0m")
		printSortedFrequencies(calcFreq, "35")
	}
}

func PrintHelp() {
	fmt.Println("Використання: go run . [analyze|help|version]")
	fmt.Println("  analyze --mode online|offline --count <5-100> --competition <назва> [--seed N] [--save файл.json] [--report звіт.html] [--export-frequency частоти.json]")
	fmt.Println("  analyze --mode offline [--input dataset.json] [--report звіт.html] [--export-frequency частоти.json]")
}
