package config

import (
	"errors"
	"net"
	"net/url"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Environment string
	Port        string
	DatabaseURL string
}

// Load reads an optional .env file without overriding exported variables.
func Load(filename string) (Config, error) {
	if err := godotenv.Load(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		// A dotenv parse error can include the contents of a secret.
		return Config{}, errors.New("cannot load .env: check permissions and syntax")
	}
	if os.Getenv("DATABASE_URL") == "" && os.Getenv("DB_PASSWORD") != "" && os.Getenv("DB_USER") == "" {
		return Config{}, errors.New("set DB_USER when specifying DB_PASSWORD")
	}
	env := getEnv("ENV", "development")
	return Config{
		Environment: env,
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: databaseURL(env),
	}, nil
}

func databaseURL(env string) string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}

	sslMode := "disable"
	if env == "production" {
		sslMode = "verify-full"
	}
	options := url.Values{
		"sslmode":  {getEnv("DB_SSLMODE", sslMode)},
		"timezone": {"UTC"},
	}
	dsn := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(getEnv("DB_HOST", "localhost"), getEnv("DB_PORT", "5432")),
		Path:     "/" + getEnv("DB_NAME", "inventory_db"),
		RawQuery: options.Encode(),
	}
	if user := os.Getenv("DB_USER"); user != "" {
		dsn.User = url.UserPassword(user, os.Getenv("DB_PASSWORD"))
	}
	return dsn.String()
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
