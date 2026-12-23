package config

import (
	"log/slog"
	"maps"
	"strings"
	"testing"
)

// env is a fake environment for parse.
type env map[string]string

func (e env) lookup(name string) (string, bool) {
	value, ok := e[name]
	return value, ok
}

// required is an environment with a value for every required setting, with changes on top.
func required(changes env) env {
	environment := env{
		"DATABASE_URL": "postgres://db/x", "AUTH_ISSUER": "http://id.test/realms/x",
		"AUTH_AUDIENCE": "api", "AUTH_JWKS_URL": "https://id.test/keys",
	}
	maps.Copy(environment, changes)
	return environment
}

func TestParseDefaults(t *testing.T) {
	cfg, err := parse(required(nil).lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Port: 8080, DatabaseURL: "postgres://db/x", LogLevel: slog.LevelInfo,
		AuthIssuer: "http://id.test/realms/x", AuthAudience: "api", AuthJWKSURL: "https://id.test/keys",
	}
	if cfg != want {
		t.Errorf("cfg = %+v, want %+v", cfg, want)
	}
}

func TestParseReadsEverySetting(t *testing.T) {
	cfg, err := parse(required(env{"PORT": "9090", "HOST": "127.0.0.1", "LOG_LEVEL": "debug"}).lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Port: 9090, Host: "127.0.0.1", DatabaseURL: "postgres://db/x", LogLevel: slog.LevelDebug,
		AuthIssuer: "http://id.test/realms/x", AuthAudience: "api", AuthJWKSURL: "https://id.test/keys",
	}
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
		{
			name: "nothing set", env: env{},
			want: []string{"DATABASE_URL is required", "AUTH_ISSUER is required", "AUTH_AUDIENCE is required", "AUTH_JWKS_URL is required"},
		},
		{name: "issuer with no scheme", env: env{"AUTH_ISSUER": "id.test/x"}, want: []string{`AUTH_ISSUER "id.test/x"`}},
		{name: "key URL not http", env: env{"AUTH_JWKS_URL": "file:///keys"}, want: []string{`AUTH_JWKS_URL "file:///keys"`}},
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
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := parse(testCase.env.lookup)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			for _, wantText := range testCase.want {
				if !strings.Contains(err.Error(), wantText) {
					t.Errorf("error %q does not mention %q", err, wantText)
				}
			}
		})
	}
}
