package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestConfigureGin(t *testing.T) {
	original := gin.Mode()
	t.Cleanup(func() { gin.SetMode(original) })

	t.Setenv(gin.EnvGinMode, "")
	configureGin("development")
	require.Equal(t, gin.ReleaseMode, gin.Mode())

	t.Setenv(gin.EnvGinMode, "debug")
	configureGin("development")
	require.Equal(t, gin.DebugMode, gin.Mode())

	configureGin("production")
	require.Equal(t, gin.ReleaseMode, gin.Mode())
}

func TestDatabaseStartupLogs(t *testing.T) {
	if os.Getenv("INVENTORY_TEST_STARTUP") == "1" {
		main()
		return
	}

	// Exercise log.Fatal and GORM logging in a child process with no local .env.
	const password = "startup-test-password"
	for _, tc := range []struct{ name, dsn, diagnostic string }{
		{"invalid port", "", "DB_PORT"},
		{"invalid URL", "postgres://app:" + password + "@localhost:invalid/db", "Invalid PostgreSQL configuration"},
		{"missing socket", "host=/nonexistent-inventory-test-socket user=app password=" + password, "Failed to connect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestDatabaseStartupLogs$")
			cmd.Dir = t.TempDir()
			cmd.Env = []string{
				"INVENTORY_TEST_STARTUP=1", "DATABASE_URL=" + tc.dsn,
				"DB_USER=app", "DB_PASSWORD=" + password, "DB_PORT=invalid",
			}
			output, err := cmd.CombinedOutput()
			require.Error(t, err)
			require.Contains(t, string(output), tc.diagnostic)
			require.NotContains(t, string(output), password)
		})
	}
}
