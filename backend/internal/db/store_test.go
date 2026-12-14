package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

func TestMySQLStoreIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 with TEST_DB_* env vars to run MySQLStore integration test")
	}

	port := 3306
	if p := os.Getenv("TEST_DB_PORT"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil {
			t.Fatalf("invalid TEST_DB_PORT: %v", err)
		}
		port = parsed
	}
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "test_macwell_seo"
	}

	cfg := config.Config{
		DBHost:            host,
		DBPort:            port,
		DBName:            dbName,
		DBUser:            os.Getenv("TEST_DB_USER"),
		DBPassword:        os.Getenv("TEST_DB_PASSWORD"),
		DBTLSMode:         "false",
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    2,
		DBConnMaxLifetime: 5 * time.Minute,
	}

	migSQLDB, err := sql.Open("mysql", BuildMySQLConfig(cfg, true).FormatDSN())
	if err != nil {
		t.Fatalf("open migration db: %v", err)
	}
	driver, err := mysqlmigrate.WithInstance(migSQLDB, &mysqlmigrate.Config{MigrationsTable: "schema_migrations", DatabaseName: cfg.DBName})
	if err != nil {
		t.Fatalf("mysql migrate driver: %v", err)
	}
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatalf("iofs source: %v", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", driver)
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("apply migrations: %v", err)
	}
	_, _ = m.Close()

	ctx := context.Background()
	sqlDB, err := OpenMySQL(ctx, cfg)
	if err != nil {
		t.Fatalf("OpenMySQL failed: %v", err)
	}
	defer sqlDB.Close()

	store := NewMySQLStore(sqlDB)
	if err := store.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	email := "integration-test-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@macwelltechnologies.com"
	hash, err := auth.HashPassword("IntegrationTestPass123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	user, err := store.CreateUser(ctx, email, "Integration Test", hash, auth.RoleAdmin)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	defer func() {
		_, _ = sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, user.ID)
	}()

	fetched, err := store.GetUserByEmail(ctx, email)
	if err != nil || fetched.ID != user.ID {
		t.Fatalf("GetUserByEmail failed: got %+v err=%v", fetched, err)
	}

	ov, err := store.GetOverviewMetrics(ctx)
	if err != nil {
		t.Fatalf("GetOverviewMetrics failed: %v", err)
	}
	if ov.SitesCount < 0 {
		t.Fatalf("unexpected negative sites_count: %d", ov.SitesCount)
	}
}
