package main

import (
	"crypto/tls"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseArgs(t *testing.T) {
	if _, err := parseArgs([]string{"-help"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-help: got %v, want flag.ErrHelp", err)
	}
	if _, err := parseArgs([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: got %v, want flag.ErrHelp", err)
	}
	if _, err := parseArgs([]string{"-nope"}); err == nil {
		t.Error("unknown flag: want an error")
	}
	if _, err := parseArgs([]string{"-commands", "PING", "GET", "k"}); err == nil {
		t.Error("-commands with positional command: want an error")
	}
	for _, bad := range [][]string{{"-timeout", "-1s"}, {"-dialTimeout", "0"}, {"-timeout", "abc"}} {
		if _, err := parseArgs(bad); err == nil {
			t.Errorf("parseArgs(%q): want an error", bad)
		}
	}
	cfg, err := parseArgs([]string{"-db", "0", "GET", "k"})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.dbSet || strings.Join(cfg.args, " ") != "GET k" {
		t.Errorf("got dbSet=%v args=%q", cfg.dbSet, cfg.args)
	}
}

func TestRedisOptions(t *testing.T) {
	env := func(vals map[string]string) func(string) string {
		return func(k string) string { return vals[k] }
	}
	noEnv := env(nil)
	pwEnv := env(map[string]string{"REDIS_PASSWORD": "from-env"})

	tests := []struct {
		name         string
		args         []string
		getenv       func(string) string
		wantAddr     string
		wantUser     string
		wantPassword string
		wantDB       int
		wantTLS      bool
		wantInsecure bool

		wantReadTimeout time.Duration // zero means "no limit" (-1)
		wantDialTimeout time.Duration // zero means the default
	}{
		{name: "defaults", getenv: noEnv, wantAddr: "localhost:6379"},
		{name: "host and port", args: []string{"-uri", "redis.example.com:6380", "-db", "3"}, getenv: noEnv, wantAddr: "redis.example.com:6380", wantDB: 3},
		{name: "password from env", getenv: pwEnv, wantAddr: "localhost:6379", wantPassword: "from-env"},
		{name: "password flag beats env", args: []string{"-password", "flag"}, getenv: pwEnv, wantAddr: "localhost:6379", wantPassword: "flag"},
		{name: "redis URL", args: []string{"-uri", "redis://u:p@h:1234/2"}, getenv: pwEnv, wantAddr: "h:1234", wantUser: "u", wantPassword: "p", wantDB: 2},
		{name: "URL without password uses env", args: []string{"-uri", "redis://h"}, getenv: pwEnv, wantAddr: "h:6379", wantPassword: "from-env"},
		{name: "flags beat URL", args: []string{"-uri", "redis://u:p@h/2", "-user", "u2", "-password", "p2", "-db", "0"}, getenv: noEnv, wantAddr: "h:6379", wantUser: "u2", wantPassword: "p2"},
		{name: "rediss URL enables TLS", args: []string{"-uri", "rediss://h:6380"}, getenv: noEnv, wantAddr: "h:6380", wantTLS: true},
		{name: "tls flag", args: []string{"-tls"}, getenv: noEnv, wantAddr: "localhost:6379", wantTLS: true},
		{name: "tls and insecure", args: []string{"-tls", "-insecure"}, getenv: noEnv, wantAddr: "localhost:6379", wantTLS: true, wantInsecure: true},
		{name: "insecure alone does not enable TLS", args: []string{"-insecure"}, getenv: noEnv, wantAddr: "localhost:6379"},
	}
	tests = append(tests,
		struct {
			name         string
			args         []string
			getenv       func(string) string
			wantAddr     string
			wantUser     string
			wantPassword string
			wantDB       int
			wantTLS      bool
			wantInsecure bool

			wantReadTimeout time.Duration
			wantDialTimeout time.Duration
		}{name: "timeouts", args: []string{"-timeout", "2m", "-dialTimeout", "1500ms"}, getenv: noEnv, wantAddr: "localhost:6379", wantReadTimeout: 2 * time.Minute, wantDialTimeout: 1500 * time.Millisecond},
	)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.wantReadTimeout == 0 {
				tt.wantReadTimeout = -1
			}
			if tt.wantDialTimeout == 0 {
				tt.wantDialTimeout = defaultDialTimeout
			}
			cfg, err := parseArgs(tt.args)
			if err != nil {
				t.Fatal(err)
			}
			opts, err := cfg.redisOptions(tt.getenv, slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}
			if opts.Addr != tt.wantAddr || opts.Username != tt.wantUser || opts.Password != tt.wantPassword || opts.DB != tt.wantDB {
				t.Errorf("got addr=%q user=%q password=%q db=%d", opts.Addr, opts.Username, opts.Password, opts.DB)
			}
			if gotTLS := opts.TLSConfig != nil; gotTLS != tt.wantTLS {
				t.Fatalf("TLS = %v, want %v", gotTLS, tt.wantTLS)
			}
			if opts.TLSConfig != nil {
				if opts.TLSConfig.InsecureSkipVerify != tt.wantInsecure {
					t.Errorf("InsecureSkipVerify = %v, want %v", opts.TLSConfig.InsecureSkipVerify, tt.wantInsecure)
				}
				if opts.TLSConfig.MinVersion < tls.VersionTLS12 {
					t.Errorf("MinVersion = %x, want at least TLS 1.2", opts.TLSConfig.MinVersion)
				}
			}
			if opts.PoolSize != 1 || opts.MaxRetries != -1 || opts.ReadTimeout != tt.wantReadTimeout || opts.DialTimeout != tt.wantDialTimeout {
				t.Errorf("session settings: PoolSize=%d MaxRetries=%d ReadTimeout=%v DialTimeout=%v", opts.PoolSize, opts.MaxRetries, opts.ReadTimeout, opts.DialTimeout)
			}
		})
	}
}

func TestRedisOptionsErrors(t *testing.T) {
	dir := t.TempDir()
	notPEM := filepath.Join(dir, "ca.txt")
	if err := os.WriteFile(notPEM, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"bad scheme":      {"-uri", "http://h"},
		"bad URL db":      {"-uri", "redis://h/x"},
		"missing CA file": {"-cacert", filepath.Join(dir, "missing.pem")},
		"CA file not PEM": {"-cacert", notPEM},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := parseArgs(args)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := cfg.redisOptions(func(string) string { return "" }, slog.New(slog.DiscardHandler)); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestNewLogger(t *testing.T) {
	tests := []struct {
		level      string
		wantDebug  bool
		wantErrors bool
		wantWarn   bool // the "invalid log level" warning
	}{
		{"debug", true, true, false},
		{"warn", false, true, false},
		{"fatal", false, true, false},
		{"bogus", false, true, true},
		{"", false, true, true},
	}
	for _, tt := range tests {
		var b strings.Builder
		logger := newLogger(&b, tt.level)
		if got := strings.Contains(b.String(), "invalid log level"); got != tt.wantWarn {
			t.Errorf("level %q: invalid-level warning = %v, want %v", tt.level, got, tt.wantWarn)
		}
		if got := logger.Enabled(t.Context(), slog.LevelDebug); got != tt.wantDebug {
			t.Errorf("level %q: debug enabled = %v, want %v", tt.level, got, tt.wantDebug)
		}
		if got := logger.Enabled(t.Context(), slog.LevelError); got != tt.wantErrors {
			t.Errorf("level %q: error enabled = %v, want %v", tt.level, got, tt.wantErrors)
		}
	}
}
