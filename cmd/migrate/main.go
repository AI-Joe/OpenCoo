package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/AI-Joe/coo/internal/repository"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const migrationsPath = "internal/repository/migrations"

type config struct {
	PostgresDSN string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Printf("migration error: %v", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return usageError()
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	db, err := openDB(cfg.PostgresDSN)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("close postgres: %v", closeErr)
		}
	}()

	migrator := repository.NewMigrator(db, migrationsPath)
	switch args[0] {
	case "up":
		return migrator.Up()
	case "down":
		return migrator.Down()
	case "version":
		version, err := migrator.Version()
		if err != nil {
			return err
		}
		fmt.Println(version)
		return nil
	default:
		return usageError()
	}
}

func loadConfig() (config, error) {
	dsn := strings.TrimSpace(os.Getenv("BIMP_POSTGRES_DSN"))
	if dsn == "" {
		return config{}, errors.New("BIMP_POSTGRES_DSN is required")
	}
	return config{PostgresDSN: dsn}, nil
}

func openDB(dsn string) (*sql.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	return db, nil
}

func usageError() error {
	return errors.New("usage: migrate <up|down|version>")
}
