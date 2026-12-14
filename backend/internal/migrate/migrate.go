package migrate

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

// NewRunner constructs a golang-migrate instance backed by embedded SQL files.
func NewRunner(cfg config.Config) (*migrate.Migrate, func() error, error) {
	dsn := db.BuildMySQLConfig(cfg, true).FormatDSN()
	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("open migration db: %w", err)
	}

	driver, err := mysql.WithInstance(sqlDB, &mysql.Config{
		MigrationsTable: "schema_migrations",
		DatabaseName:    cfg.DBName,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("mysql migration driver: %w", err)
	}

	sourceDriver, err := iofs.New(migrations.FS, ".")
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("iofs migration source: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", sourceDriver, "mysql", driver)
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("create migrator: %w", err)
	}

	cleanup := func() error {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			return srcErr
		}
		return dbErr
	}
	return m, cleanup, nil
}

// Up applies all pending SQL migrations and treats ErrNoChange as success.
func Up(cfg config.Config) error {
	m, cleanup, err := NewRunner(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = cleanup() }()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}

// DownSteps rolls back n migrations.
func DownSteps(cfg config.Config, steps int) error {
	if steps <= 0 {
		return fmt.Errorf("steps must be positive")
	}
	m, cleanup, err := NewRunner(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = cleanup() }()

	if err := m.Steps(-steps); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate down %d: %w", steps, err)
	}
	return nil
}

// Version returns the current applied migration version and dirty flag.
func Version(cfg config.Config) (uint, bool, error) {
	m, cleanup, err := NewRunner(cfg)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = cleanup() }()

	v, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	return v, dirty, err
}
