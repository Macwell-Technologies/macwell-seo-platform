package db

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
)

// BuildMySQLConfig creates a structured MySQL driver configuration without unsafe string DSN concatenation.
func BuildMySQLConfig(cfg config.Config, multiStatements bool) *mysql.Config {
	mc := mysql.NewConfig()
	mc.User = cfg.DBUser
	mc.Passwd = cfg.DBPassword
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(cfg.DBHost, strconv.Itoa(cfg.DBPort))
	mc.DBName = cfg.DBName
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Collation = "utf8mb4_unicode_ci"
	mc.AllowNativePasswords = true
	mc.MultiStatements = multiStatements
	mc.Params = map[string]string{"time_zone": "'+00:00'"}
	mc.Timeout = 10 * time.Second
	mc.ReadTimeout = 15 * time.Second
	mc.WriteTimeout = 15 * time.Second
	if cfg.DBTLSMode != "" && cfg.DBTLSMode != "false" {
		mc.TLSConfig = cfg.DBTLSMode
	}
	return mc
}

// OpenMySQL initializes a pooled *sql.DB connection and verifies connectivity via PingContext.
func OpenMySQL(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	dsn := BuildMySQLConfig(cfg, false).FormatDSN()
	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql pool: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}
	return sqlDB, nil
}
