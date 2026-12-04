// Package config is the application's configuration: config/config.yaml with every key overridable from the
// environment as GO_<SECTION>_<KEY> (GO_HTTP_PORT, GO_DATABASE_CONNECTION, GO_HTTP_MAXBODYBYTES, ...).
package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type environment string

const (
	// EnvLocal represents the local environment.
	EnvLocal environment = "local"

	// EnvTest represents the test environment.
	EnvTest environment = "test"

	// EnvDevelopment represents the development environment.
	EnvDevelopment environment = "dev"

	// EnvStaging represents the staging environment.
	EnvStaging environment = "staging"

	// EnvQA represents the qa environment.
	EnvQA environment = "qa"

	// EnvProduction represents the production environment.
	EnvProduction environment = "prod"
)

type (
	// Config stores complete configuration.
	Config struct {
		HTTP     HTTPConfig
		App      AppConfig
		Database DatabaseConfig
	}

	// HTTPConfig stores HTTP configuration: where to listen, and every limit of the server. The defaults in
	// config.yaml suit a short JSON API; tune them against the gateway in front of it and the measured payloads.
	HTTPConfig struct {
		Hostname string
		Port     uint16

		// ReadHeaderTimeout, ReadTimeout, WriteTimeout and IdleTimeout are the socket limits of http.Server.
		ReadHeaderTimeout time.Duration
		ReadTimeout       time.Duration
		WriteTimeout      time.Duration
		IdleTimeout       time.Duration

		// MaxHeaderBytes bounds the request line and headers.
		MaxHeaderBytes int

		// MaxBodyBytes bounds the request body, by Content-Length and by the bytes actually read.
		MaxBodyBytes int64

		// RequestTimeout is the budget of the context of one request: everything a request calls, the database
		// included, has to finish inside it.
		RequestTimeout time.Duration

		// ShutdownTimeout is how long the requests being served have to finish once the process is told to stop.
		ShutdownTimeout time.Duration

		TLS struct {
			Enabled     bool
			Certificate string
			Key         string
		}
	}

	// AppConfig stores application configuration.
	AppConfig struct {
		Name string

		Environment environment
	}

	// DatabaseConfig stores the database configuration.
	DatabaseConfig struct {
		// Connection is the PostgreSQL connection string used for application data.
		Connection string

		// TestConnection is the PostgreSQL connection string used when running tests.
		// $RAND will be automatically replaced with a random value, which is used to give each test
		// process its own throwaway schema via search_path.
		TestConnection string

		// KeepTestSchema leaves the test schema in place when the server stops, so that a test can start another
		// server on it, as a restart does. Only read in the test environment.
		KeepTestSchema bool
	}
)

// defaultDirs are where config.yaml is looked for after the directories Load is given: the working directory,
// its config folder, and the config folder one and two levels up, which is where the file is when the process
// runs from the repository root, from the folder of a command, or from the folder of a package under test.
var defaultDirs = []string{".", "config", "../config", "../../config"}

// Load reads config.yaml and applies the overrides getenv knows of. It is given the environment as a function,
// and not read from the process, so that a caller (the server, a command, a test) decides what the
// configuration sees.
//
// The file is searched for in dirs first and then in defaultDirs. Every key of the file can be overridden with
// the variable GO_<SECTION>_<KEY>, upper case, with a dot in the key written as an underscore:
// http.port is GO_HTTP_PORT and database.testConnection is GO_DATABASE_TESTCONNECTION. A variable that is empty
// is the same as one that is not set, so the value in the file is kept; and a key has to be in the file for its
// variable to be read, which is why config.yaml lists every key, with an empty value for a secret.
func Load(getenv func(string) string, dirs ...string) (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	for _, dir := range slices.Concat(dirs, defaultDirs) {
		v.AddConfigPath(dir)
	}

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	for _, key := range v.AllKeys() {
		name := "GO_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
		if value := getenv(name); value != "" {
			v.Set(key, value)
		}
	}

	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if err := c.HTTP.validate(); err != nil {
		return nil, fmt.Errorf("config http: %w", err)
	}

	return &c, nil
}

// validate refuses a limit that is not there. http.Server reads a timeout of zero as no timeout at all, and a body
// limit of zero would refuse every body, so a missing key is an error and never an open door.
func (h HTTPConfig) validate() error {
	var errs []error
	for _, limit := range []struct {
		key      string
		positive bool
	}{
		{"readHeaderTimeout", h.ReadHeaderTimeout > 0},
		{"readTimeout", h.ReadTimeout > 0},
		{"writeTimeout", h.WriteTimeout > 0},
		{"idleTimeout", h.IdleTimeout > 0},
		{"requestTimeout", h.RequestTimeout > 0},
		{"shutdownTimeout", h.ShutdownTimeout > 0},
		{"maxHeaderBytes", h.MaxHeaderBytes > 0},
		{"maxBodyBytes", h.MaxBodyBytes > 0},
	} {
		if !limit.positive {
			errs = append(errs, fmt.Errorf("%s must be positive", limit.key))
		}
	}

	return errors.Join(errs...)
}
