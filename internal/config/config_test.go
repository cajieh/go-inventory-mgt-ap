package config

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

func cleanEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"ENV", "PORT", "DATABASE_URL", "DB_HOST", "DB_PORT", "DB_NAME",
		"DB_USER", "DB_PASSWORD", "DB_SSLMODE",
	} {
		// godotenv treats even an empty exported variable as an override.
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func TestLoadDotenv(t *testing.T) {
	cleanEnv(t)
	file := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(file, []byte(`ENV=production
PORT=8000
DB_HOST=::1
DB_PORT=5544
DB_NAME='inventory test'
DB_USER='test @user'
DB_PASSWORD='pass word@:/?#%&$'
`), 0600))
	t.Setenv("PORT", "9000")

	cfg, err := Load(file)
	require.NoError(t, err)
	require.Equal(t, "9000", cfg.Port)
	require.Equal(t, "production", cfg.Environment)
	db, err := pgx.ParseConfig(cfg.DatabaseURL)
	require.NoError(t, err)
	require.Equal(t, "::1", db.Host)
	require.EqualValues(t, 5544, db.Port)
	require.Equal(t, "inventory test", db.Database)
	require.Equal(t, "test @user", db.User)
	require.Equal(t, "pass word@:/?#%&$", db.Password)
	require.Equal(t, "UTC", db.RuntimeParams["timezone"])
	require.NotNil(t, db.TLSConfig)
	require.False(t, db.TLSConfig.InsecureSkipVerify)
	require.Empty(t, db.Fallbacks)
}

func TestLoadWithoutFile(t *testing.T) {
	cleanEnv(t)
	file := filepath.Join(t.TempDir(), ".env")
	cfg, err := Load(file)
	require.NoError(t, err)
	require.Equal(t, "development", cfg.Environment)
	require.Equal(t, "8080", cfg.Port)
	dsn, err := url.Parse(cfg.DatabaseURL)
	require.NoError(t, err)
	require.Equal(t, "localhost:5432", dsn.Host)
	require.Equal(t, "/inventory_db", dsn.Path)
	require.Nil(t, dsn.User)
	require.Equal(t, "disable", dsn.Query().Get("sslmode"))

	t.Setenv("ENV", "production")
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("DB_USER", "local")
	t.Setenv("PGPASSWORD", "driver-default")
	cfg, err = Load(file)
	require.NoError(t, err)
	dsn, err = url.Parse(cfg.DatabaseURL)
	require.NoError(t, err)
	require.Equal(t, "require", dsn.Query().Get("sslmode"))
	_, supplied := dsn.User.Password()
	require.False(t, supplied)
	db, err := pgx.ParseConfig(cfg.DatabaseURL)
	require.NoError(t, err)
	require.Equal(t, "driver-default", db.Password)
}

func TestDatabaseURLOverride(t *testing.T) {
	cleanEnv(t)
	const override = "postgres://app@db.example.com/custom?sslmode=require"
	t.Setenv("DATABASE_URL", override)
	t.Setenv("DB_NAME", "ignored")
	t.Setenv("DB_PORT", "ignored")
	cfg, err := Load(filepath.Join(t.TempDir(), ".env"))
	require.NoError(t, err)
	require.Equal(t, override, cfg.DatabaseURL)
}

func TestInvalidConfiguration(t *testing.T) {
	cleanEnv(t)
	file := filepath.Join(t.TempDir(), ".env")
	t.Setenv("DB_PASSWORD", "private")
	_, err := Load(file)
	require.ErrorContains(t, err, "DB_USER")
	require.NoError(t, os.WriteFile(file, []byte("DB_PASSWORD='private"), 0600))
	_, err = Load(file)
	require.ErrorContains(t, err, ".env")
	require.NotContains(t, err.Error(), "private")
}

func TestInvalidDatabasePort(t *testing.T) {
	cleanEnv(t)
	t.Setenv("DB_USER", "app")
	t.Setenv("DB_PASSWORD", "private")
	for _, port := range []string{"invalid", "0", "-1", "65536"} {
		t.Setenv("DB_PORT", port)
		_, err := Load(filepath.Join(t.TempDir(), ".env"))
		require.ErrorContains(t, err, "DB_PORT")
		require.NotContains(t, err.Error(), "private")
	}
}
