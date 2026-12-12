package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"football-stats/analyzer"
)

func Cli(args []string) {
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
		(visited["report"] && strings.TrimSpace(*reportPath) == "") {
		fmt.Fprintln(os.Stderr, "Шлях у прапорці не може бути порожнім")
		os.Exit(2)
	}
	if *savePath != "" && *reportPath != "" && *savePath == *reportPath {
		fmt.Fprintln(os.Stderr, "--save і --report не можуть вказувати на один файл")
		os.Exit(2)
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

	savedJSON := false
	if *savePath != "" {
		ds := analyzer.Dataset{
			SchemaVersion: 1,
			Variant:       11,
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

func printAnalysis(values []int, res analyzer.AnalysisResult, calcNums []int) {
	fmt.Println("\033[1m\033[36mДані:\033[0m", values)
	fmt.Println("\033[1m\033[33mСума:\033[0m", "\033[33m", res.Sum, "\033[0m")
	fmt.Println("\033[1m\033[34mМінімум:\033[0m", "\033[34m", res.Min, "\033[0m")
	fmt.Println("\033[1m\033[32mМаксимум:\033[0m", "\033[32m", res.Max, "\033[0m")
	fmt.Printf("\033[1m\033[35mСереднє:\033[0m \033[35m%.2f\033[0m\n", res.Avg)

	fmt.Println("\033[1m\033[33mПовторювані значення (через карту):\033[0m")
	for k, v := range res.Frequencies {
		fmt.Println("\033[36mЗначення\033[0m", k, "\033[36mзустрічається\033[0m", v, "\033[36mраз(ів)\033[0m")
	}

	if len(calcNums) > 0 {
		calcFreq := analyzer.CountFrequencies(calcNums)
		fmt.Println("\033[1m\033[32mЧастота --calculation:\033[0m")
		for k, v := range calcFreq {
			fmt.Println("\033[35mЗначення\033[0m", k, "\033[35mзустрічається\033[0m", v, "\033[35mраз(ів)\033[0m")
		}
	}
}

func PrintHelp() {
	fmt.Println("Використання: go run . [analyze|help|version]")
	fmt.Println("  analyze [--mode online|offline] --count <5-100> --competition <назва> [--seed N] [--save файл.json] [--report звіт.html]")
	fmt.Println("  analyze --mode offline [--input dataset.json] [--report звіт.html]")
	fmt.Println("  Наявні вихідні файли не перезаписуються.")
}
