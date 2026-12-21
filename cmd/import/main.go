// Command import loads the old tracker's statistics.md into the database,
// once. It adds the dates the database lacks and skips those already stored
// with the same values; a date stored with different values stops it before
// anything is written. -dry-run only parses and checks the file.
//
//	DATABASE_URL=… go run ./cmd/import -file statistics.md
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"calorie_tracker/internal/app/adapter/statsmd"
	"calorie_tracker/internal/app/adapter/store"
	"calorie_tracker/internal/app/infrastructure/postgres"
	"calorie_tracker/internal/app/usecase/diary"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "import:", err)
		os.Exit(1)
	}
}

func run() error {
	file := flag.String("file", "statistics.md", "the statistics.md to import")
	dryRun := flag.Bool("dry-run", false, "parse and check the file, touch no database")
	flag.Parse()
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	entries, err := statsmd.Parse(raw)
	if err != nil {
		return err
	}
	tracked := 0
	for _, e := range entries {
		if e.Status == "tracked" {
			tracked++
		}
	}
	fmt.Printf("%s: %d dates (%d with nutrition tracked)", *file, len(entries), tracked)
	if len(entries) > 0 {
		fmt.Printf(", %s … %s", entries[0].Date, entries[len(entries)-1].Date)
	}
	fmt.Println()
	if *dryRun {
		return nil
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pg, err := postgres.Open(ctx, dbURL, "", os.Getenv("DATABASE_ALLOW_LOCAL") == "1")
	if err != nil {
		return err
	}
	defer pg.Close()
	db, err := store.New(ctx, store.Settings{DB: pg})
	if err != nil {
		return err
	}
	uc, err := diary.New(ctx, diary.Settings{Store: db, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))})
	if err != nil {
		return err
	}
	res, err := uc.Import(ctx, entries)
	if err != nil {
		return err
	}
	fmt.Printf("inserted %d, already stored %d\n", res.Inserted, res.Same)
	return nil
}
