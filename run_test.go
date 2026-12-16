package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Integration tests need Redis at $REDIS_URL (default localhost:6379, password
// from $REDIS_PASSWORD). They are skipped when Redis is unreachable, except in
// CI ($CI set), where a missing Redis is a failure.

func redisAddr(t *testing.T) string {
	t.Helper()
	addr := os.Getenv("REDIS_URL")
	if addr == "" {
		addr = "localhost:6379"
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD"), MaxRetries: -1})
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("Redis at %s is required in CI: %v", addr, err)
		}
		t.Skipf("Redis at %s is not reachable: %v", addr, err)
	}
	return addr
}

type result struct {
	stdout, stderr string
	code           int
}

func runRedish(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var stdout, stderr strings.Builder
	code := run(t.Context(), args, strings.NewReader(stdin), &stdout, &stderr, os.Getenv)
	return result{stdout.String(), stderr.String(), code}
}

// key returns a key that is unique to the test and deleted afterwards.
func key(t *testing.T, addr, name string) string {
	t.Helper()
	k := fmt.Sprintf("redish:test:%s:%d:%s", t.Name(), time.Now().UnixNano(), name)
	t.Cleanup(func() {
		client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD")})
		defer func() { _ = client.Close() }()
		client.Del(context.Background(), k)
	})
	return k
}

func TestRunWithoutRedis(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{"help", []string{"-help"}, exitOK, "Usage of Redish", ""},
		{"version", []string{"-version"}, exitOK, "Redish - the redis-cli - version:", ""},
		{"unknown flag", []string{"-nope"}, exitUsage, "", "flag provided but not defined"},
		{"invalid URL", []string{"-uri", "ftp://h"}, exitUsage, "", "invalid -uri"},
		{"connection refused", []string{"-uri", "127.0.0.1:1", "PING"}, exitFailure, "", "cannot connect to 127.0.0.1:1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runRedish(t, "", tt.args...)
			if r.code != tt.wantCode || !strings.Contains(r.stdout, tt.wantOut) || !strings.Contains(r.stderr, tt.wantErr) {
				t.Errorf("got code=%d stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestRunAgainstRedis(t *testing.T) {
	addr := redisAddr(t)
	k := key(t, addr, "string")
	h := key(t, addr, "hash")

	tests := []struct {
		name     string
		stdin    string
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{
			name:    "commands with quoting",
			args:    []string{"-uri", addr, "-commands", fmt.Sprintf(`SET %s "hello world;!";GET %s;DEL %s`, k, k, k)},
			wantOut: "OK\nhello world;!\n1\n",
		},
		{
			name:    "command as arguments",
			args:    []string{"-uri", addr, "SET", k, "two words"},
			wantOut: "OK\n",
		},
		{
			name:    "missing key prints nil and succeeds",
			args:    []string{"-uri", addr, "GET", k + ":missing"},
			wantOut: "nil\n",
		},
		{
			name:    "hash reply (RESP3 map) is printed",
			args:    []string{"-uri", addr, "-commands", fmt.Sprintf("HSET %s f2 v2 f1 v1;HGETALL %s", h, h)},
			wantOut: "2\nf1\nv1\nf2\nv2\n",
		},
		{
			name:     "failing command sets exit code but later commands run",
			args:     []string{"-uri", addr, "-commands", "SET onlykey;PING"},
			wantCode: exitFailure,
			wantOut:  "PONG\n",
			wantErr:  "(error) ERR wrong number of arguments",
		},
		{
			name:    "stdin script on one connection (MULTI/EXEC) stops at exit",
			args:    []string{"-uri", addr},
			stdin:   fmt.Sprintf("MULTI\nSET %s v\nGET %s\nEXEC\nexit\nPING\n", k, k),
			wantOut: "OK\nQUEUED\nQUEUED\nOK\nv\n",
		},
		{
			name:    "SELECT persists for the following commands",
			args:    []string{"-uri", addr, "-commands", "SELECT 1;CLIENT INFO"},
			wantOut: " db=1 ",
		},
		{
			name:    "blocking command longer than 3 seconds",
			args:    []string{"-uri", addr, "BLPOP", k + ":nolist", "4"},
			wantOut: "nil\n",
		},
		{
			name:     "unterminated quote on stdin",
			args:     []string{"-uri", addr},
			stdin:    "GET \"oops\nPING\n",
			wantCode: exitFailure,
			wantOut:  "PONG\n",
			wantErr:  "unterminated",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runRedish(t, tt.stdin, tt.args...)
			if r.code != tt.wantCode || !strings.Contains(r.stdout, tt.wantOut) || !strings.Contains(r.stderr, tt.wantErr) {
				t.Errorf("got code=%d stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestRunCanceled(t *testing.T) {
	addr := redisAddr(t)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	var stdout, stderr strings.Builder
	// BLPOP blocks for up to 2 seconds; canceling the context must abort it.
	code := run(ctx, []string{"-uri", addr, "BLPOP", key(t, addr, "list"), "2"}, strings.NewReader(""), &stdout, &stderr, os.Getenv)
	if code != exitInterrupted {
		t.Errorf("got code=%d stdout=%q stderr=%q, want %d", code, stdout.String(), stderr.String(), exitInterrupted)
	}
}

// TestRunTimeout checks -timeout and -dialTimeout against a server that
// accepts connections but never answers.
func TestRunTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	conns := make(chan net.Conn, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- c // held open, never answered
		}
	}()
	t.Cleanup(func() {
		for {
			select {
			case c := <-conns:
				_ = c.Close()
			default:
				return
			}
		}
	})

	start := time.Now()
	r := runRedish(t, "", "-uri", ln.Addr().String(), "-timeout", "200ms", "PING")
	if r.code != exitFailure || !strings.Contains(r.stderr, "timeout") {
		t.Errorf("got code=%d stderr=%q, want exit %d and a timeout error", r.code, r.stderr, exitFailure)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %v, want about 200ms", elapsed)
	}
}

// TestRunPassword needs a Redis that requires $REDIS_PASSWORD (CI starts one
// with --requirepass). Without REDIS_PASSWORD it is skipped, except in CI.
func TestRunPassword(t *testing.T) {
	addr := redisAddr(t)
	password := os.Getenv("REDIS_PASSWORD")
	if password == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("REDIS_PASSWORD must be set in CI so that password login is tested")
		}
		t.Skip("REDIS_PASSWORD is not set")
	}
	noPassword := func(string) string { return "" }
	try := func(getenv func(string) string, args ...string) result {
		var stdout, stderr strings.Builder
		code := run(t.Context(), append([]string{"-uri", addr}, args...), strings.NewReader(""), &stdout, &stderr, getenv)
		return result{stdout.String(), stderr.String(), code}
	}

	if r := try(noPassword, "PING"); r.code != exitFailure || !strings.Contains(r.stderr, "NOAUTH") && !strings.Contains(r.stderr, "Authentication required") {
		t.Errorf("without password: code=%d stdout=%q stderr=%q, want a failure", r.code, r.stdout, r.stderr)
	}
	if r := try(noPassword, "-password", "wrong", "PING"); r.code != exitFailure {
		t.Errorf("wrong password: code=%d stdout=%q stderr=%q, want a failure", r.code, r.stdout, r.stderr)
	}
	if r := try(noPassword, "-password", password, "PING"); r.code != exitOK || r.stdout != "PONG\n" {
		t.Errorf("-password: code=%d stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
	fromEnv := func(k string) string {
		if k == "REDIS_PASSWORD" {
			return password
		}
		return ""
	}
	if r := try(fromEnv, "PING"); r.code != exitOK || r.stdout != "PONG\n" {
		t.Errorf("REDIS_PASSWORD: code=%d stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
}
