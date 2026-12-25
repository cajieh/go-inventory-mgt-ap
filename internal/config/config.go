package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"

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
	env := getEnv("ENV", "development")
	dsn, err := databaseURL(env)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Environment: env,
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: dsn,
	}, nil
}

func databaseURL(env string) (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	port := getEnv("DB_PORT", "5432")
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", errors.New("DB_PORT must be an integer from 1 to 65535")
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
		Host:     net.JoinHostPort(getEnv("DB_HOST", "localhost"), port),
		Path:     "/" + getEnv("DB_NAME", "inventory_db"),
		RawQuery: options.Encode(),
	}
	user, password := os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")
	switch {
	case password != "" && user == "":
		return "", errors.New("set DB_USER when specifying DB_PASSWORD")
	case password != "":
		dsn.User = url.UserPassword(user, password)
	case user != "":
		dsn.User = url.User(user)
	}
	return dsn.String(), nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
