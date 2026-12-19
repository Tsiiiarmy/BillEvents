package config

import "testing"

const testDB = "postgres://user:pass@localhost:5432/test"

// fakeEnv returns a getenv function that reads from a map instead of the real OS.
func fakeEnv(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

// withDB adds a valid DATABASE_URL, so each test only fails for the reason it's testing.
func withDB(vars map[string]string) map[string]string {
	out := map[string]string{"DATABASE_URL": testDB}
	for k, v := range vars {
		out[k] = v
	}
	return out
}

func TestLoadUsesDefaults(t *testing.T) {
	cfg, err := Load(fakeEnv(withDB(nil)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "development" {
		t.Errorf("Env = %q, want %q", cfg.Env, "development")
	}
	if cfg.Addr != "localhost:8080" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, "localhost:8080")
	}
}

func TestLoadReadsValues(t *testing.T) {
	cfg, err := Load(fakeEnv(withDB(map[string]string{
		"APP_ENV":   "production",
		"HTTP_ADDR":    "0.0.0.0:9090",
		"CORS_ORIGINS": "https://organizer.billevents.et",
	})))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.IsProduction() {
		t.Error("expected production")
	}
	if cfg.Addr != "0.0.0.0:9090" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, "0.0.0.0:9090")
	}
	if cfg.DatabaseURL != testDB {
		t.Error("DatabaseURL was not read")
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"unknown environment", map[string]string{"APP_ENV": "staging"}},
		{"typo in environment", map[string]string{"APP_ENV": "prodution"}},
		{"address without port", map[string]string{"HTTP_ADDR": "localhost"}},
		{"missing database URL", map[string]string{"DATABASE_URL": ""}},
		{"CORS origin without scheme", map[string]string{"CORS_ORIGINS": "localhost:5174"}},
		{"wildcard CORS origin", map[string]string{"CORS_ORIGINS": "*"}},
		{"CORS origin with path", map[string]string{"CORS_ORIGINS": "https://a.com/x"}},
		{"production without CORS origins", map[string]string{"APP_ENV": "production"}},
		{"short staff key", map[string]string{"STAFF_API_KEY": "short"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(fakeEnv(withDB(tc.env))); err == nil {
				t.Error("expected an error, got nil")
			}
		})
	}
}