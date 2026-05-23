package repository

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Migrator struct {
	db             *sql.DB
	migrationsPath string
}

type migrationFile struct {
	version int
	path    string
}

func NewMigrator(db *sql.DB, migrationsPath string) *Migrator {
	return &Migrator{db: db, migrationsPath: migrationsPath}
}

func (m *Migrator) Up() error {
	if err := m.ensureSchemaMigrations(); err != nil {
		return err
	}

	current, err := m.Version()
	if err != nil {
		return err
	}

	migrations, err := m.migrationFiles("up")
	if err != nil {
		return err
	}

	for _, migration := range migrations {
		if migration.version <= current {
			continue
		}
		if err := m.applyUp(migration); err != nil {
			return err
		}
	}

	return nil
}

func (m *Migrator) Down() error {
	if err := m.ensureSchemaMigrations(); err != nil {
		return err
	}

	current, err := m.Version()
	if err != nil {
		return err
	}
	if current == 0 {
		return nil
	}

	migrations, err := m.migrationFiles("down")
	if err != nil {
		return err
	}

	for _, migration := range migrations {
		if migration.version == current {
			return m.applyDown(migration)
		}
	}

	return fmt.Errorf("down migration for version %d not found", current)
}

func (m *Migrator) Version() (int, error) {
	if err := m.ensureSchemaMigrations(); err != nil {
		return 0, err
	}

	var version sql.NullInt64
	if err := m.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		return 0, err
	}
	if !version.Valid {
		return 0, nil
	}

	return int(version.Int64), nil
}

func (m *Migrator) ensureSchemaMigrations() error {
	_, err := m.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`)
	return err
}

func (m *Migrator) migrationFiles(direction string) ([]migrationFile, error) {
	pattern := filepath.Join(m.migrationsPath, fmt.Sprintf("*.%s.sql", direction))
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}

	migrations := make([]migrationFile, 0, len(paths))
	for _, path := range paths {
		version, err := parseMigrationVersion(path)
		if err != nil {
			return nil, err
		}
		migrations = append(migrations, migrationFile{version: version, path: path})
	}

	sort.Slice(migrations, func(i, j int) bool {
		if direction == "down" {
			return migrations[i].version > migrations[j].version
		}
		return migrations[i].version < migrations[j].version
	})

	return migrations, nil
}

func parseMigrationVersion(path string) (int, error) {
	name := filepath.Base(path)
	parts := strings.SplitN(name, "_", 2)
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid migration filename %q", name)
	}

	version, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("invalid migration version in %q: %w", name, err)
	}

	return version, nil
}

func (m *Migrator) applyUp(migration migrationFile) error {
	statement, err := os.ReadFile(migration.path)
	if err != nil {
		return err
	}

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(string(statement)); err != nil {
		return fmt.Errorf("apply migration %d: %w", migration.version, err)
	}
	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES ($1)", migration.version); err != nil {
		return fmt.Errorf("record migration %d: %w", migration.version, err)
	}

	return tx.Commit()
}

func (m *Migrator) applyDown(migration migrationFile) error {
	statement, err := os.ReadFile(migration.path)
	if err != nil {
		return err
	}

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(string(statement)); err != nil {
		return fmt.Errorf("rollback migration %d: %w", migration.version, err)
	}
	if _, err := tx.Exec("DELETE FROM schema_migrations WHERE version = $1", migration.version); err != nil {
		return fmt.Errorf("remove migration %d: %w", migration.version, err)
	}

	return tx.Commit()
}
