package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// configDir is where config.yaml is, from this package: two folders up from pkg/config.
const configDir = "../../config"

// env is a getenv over a fixed set of variables, so that a test decides what the configuration sees and the
// developer's shell never does.
func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoad(t *testing.T) {
	t.Run("reads the file", func(t *testing.T) {
		cfg, err := Load(env(nil), configDir)
		require.NoError(t, err)

		assert.Equal(t, uint16(8000), cfg.HTTP.Port)
		assert.Equal(t, EnvLocal, cfg.App.Environment)
	})

	t.Run("a variable overrides a key of the file", func(t *testing.T) {
		cfg, err := Load(env(map[string]string{
			"GO_APP_ENVIRONMENT":  "abc",
			"GO_HTTP_PORT":        "9001",
			"GO_HTTP_TLS_ENABLED": "true",
		}), configDir)
		require.NoError(t, err)

		assert.Equal(t, environment("abc"), cfg.App.Environment)
		assert.Equal(t, uint16(9001), cfg.HTTP.Port, "a number is read from its text")
		assert.True(t, cfg.HTTP.TLS.Enabled, "and so is a key of a nested section")
	})

	t.Run("a variable that is empty keeps the value of the file", func(t *testing.T) {
		cfg, err := Load(env(map[string]string{"GO_HTTP_PORT": ""}), configDir)
		require.NoError(t, err)

		assert.Equal(t, uint16(8000), cfg.HTTP.Port)
	})

	t.Run("a variable is read from the environment it is given, and from no other", func(t *testing.T) {
		t.Setenv("GO_HTTP_PORT", "9002")

		cfg, err := Load(env(nil), configDir)
		require.NoError(t, err)

		assert.Equal(t, uint16(8000), cfg.HTTP.Port)
	})

	t.Run("a missing file is an error", func(t *testing.T) {
		// The default directories are searched relative to the working directory too, so run from an empty
		// one: from pkg/config the repository's own config.yaml is within reach of those defaults.
		dir := t.TempDir()
		t.Chdir(dir)
		_, err := Load(env(nil), dir)
		require.Error(t, err)
	})
}

func TestHTTPLimits(t *testing.T) {
	t.Run("the file holds the limits of a short JSON API", func(t *testing.T) {
		cfg, err := Load(env(nil), configDir)
		require.NoError(t, err)

		assert.Equal(t, 5*time.Second, cfg.HTTP.ReadHeaderTimeout)
		assert.Equal(t, 15*time.Second, cfg.HTTP.ReadTimeout)
		assert.Equal(t, 20*time.Second, cfg.HTTP.WriteTimeout)
		assert.Equal(t, time.Minute, cfg.HTTP.IdleTimeout)
		assert.Equal(t, 32<<10, cfg.HTTP.MaxHeaderBytes)
		assert.Equal(t, int64(2<<20), cfg.HTTP.MaxBodyBytes)
		assert.Equal(t, 10*time.Second, cfg.HTTP.RequestTimeout)
		assert.Equal(t, 15*time.Second, cfg.HTTP.ShutdownTimeout)
	})

	t.Run("a deployment overrides one by its variable", func(t *testing.T) {
		cfg, err := Load(env(map[string]string{
			"GO_HTTP_MAXBODYBYTES":   "1024",
			"GO_HTTP_REQUESTTIMEOUT": "2s",
		}), configDir)
		require.NoError(t, err)

		assert.Equal(t, int64(1024), cfg.HTTP.MaxBodyBytes)
		assert.Equal(t, 2*time.Second, cfg.HTTP.RequestTimeout)
	})

	t.Run("a limit that is zero is refused: http.Server would read it as no limit", func(t *testing.T) {
		_, err := Load(env(map[string]string{
			"GO_HTTP_READHEADERTIMEOUT": "0s",
			"GO_HTTP_MAXBODYBYTES":      "0",
		}), configDir)

		require.Error(t, err)
		assert.ErrorContains(t, err, "readHeaderTimeout must be positive")
		assert.ErrorContains(t, err, "maxBodyBytes must be positive")
	})
}
