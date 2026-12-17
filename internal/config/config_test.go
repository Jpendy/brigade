package config

import (
	"log/slog"
	"strings"
	"testing"
)

// env is a fake environment for parse.
type env map[string]string

func (e env) lookup(k string) (string, bool) {
	v, ok := e[k]
	return v, ok
}

func TestParseDefaults(t *testing.T) {
	cfg, err := parse(env{"DATABASE_URL": "postgres://localhost/brigade"}.lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Port: 8080, DatabaseURL: "postgres://localhost/brigade", LogLevel: slog.LevelInfo}
	if cfg != want {
		t.Errorf("cfg = %+v, want %+v", cfg, want)
	}
}

func TestParseReadsEverySetting(t *testing.T) {
	cfg, err := parse(env{"PORT": "9090", "HOST": "127.0.0.1", "DATABASE_URL": "postgres://db/x", "LOG_LEVEL": "debug"}.lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Port: 9090, Host: "127.0.0.1", DatabaseURL: "postgres://db/x", LogLevel: slog.LevelDebug}
	if cfg != want {
		t.Errorf("cfg = %+v, want %+v", cfg, want)
	}
}

// TestParseNamesEveryBadSetting checks that one error names each bad setting, so a misconfigured deploy is fixed in
// one round.
func TestParseNamesEveryBadSetting(t *testing.T) {
	tests := []struct {
		name string
		env  env
		want []string
	}{
		{name: "missing database URL", env: env{}, want: []string{"DATABASE_URL is required"}},
		{name: "empty database URL", env: env{"DATABASE_URL": ""}, want: []string{"DATABASE_URL is required"}},
		{name: "port not a number", env: env{"DATABASE_URL": "x", "PORT": "abc"}, want: []string{`PORT "abc"`}},
		{name: "port out of range", env: env{"DATABASE_URL": "x", "PORT": "70000"}, want: []string{`PORT "70000"`}},
		{name: "unknown log level", env: env{"DATABASE_URL": "x", "LOG_LEVEL": "loud"}, want: []string{`LOG_LEVEL "loud"`}},
		{
			name: "all at once",
			env:  env{"PORT": "0", "LOG_LEVEL": "loud"},
			want: []string{`PORT "0"`, "DATABASE_URL is required", `LOG_LEVEL "loud"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(tt.env.lookup)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}
