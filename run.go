package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/ergochat/readline"
	"github.com/redis/go-redis/v9"
	"golang.org/x/term"
)

// Exit codes.
const (
	exitOK          = 0
	exitFailure     = 1   // connection failed, or a command returned an error
	exitUsage       = 2   // invalid flags or configuration
	exitInterrupted = 130 // canceled by Ctrl-C or SIGTERM
)

// maxLineBytes limits one line of standard input in non-interactive mode.
const maxLineBytes = 16 << 20

// run is the whole program; main only wires it to the process.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	cfg, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printUsage(stdout)
		return exitOK
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "redish: %v\nRun 'redish -help' for usage.\n", err)
		return exitUsage
	}
	if cfg.version {
		_, _ = fmt.Fprintln(stdout, "Redish - the redis-cli - version:", versionString())
		return exitOK
	}

	logger := newLogger(stderr, cfg.logLevel)
	opts, err := cfg.redisOptions(getenv, logger)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "redish: %v\n", err)
		return exitUsage
	}

	redis.SetLogger(goRedisLogger{logger})
	client := redis.NewClient(opts)
	defer func() { _ = client.Close() }()
	// go-redis does not abort a blocking read when the context is canceled,
	// so close the connection to interrupt a running command on Ctrl-C.
	stopClose := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stopClose()

	logger.Info("connecting to Redis", "addr", opts.Addr, "user", opts.Username, "db", opts.DB, "tls", opts.TLSConfig != nil)
	if err := client.Ping(ctx).Err(); err != nil {
		if ctx.Err() != nil {
			return exitInterrupted
		}
		_, _ = fmt.Fprintf(stderr, "redish: cannot connect to %s: %v\n", opts.Addr, err)
		return exitFailure
	}
	logger.Info("connected to Redis")

	s := &session{client: client, stdout: stdout, stderr: stderr}
	switch {
	case len(cfg.args) > 0:
		code, _ := s.runCommands(ctx, [][]string{cfg.args})
		return code
	case cfg.commands != "":
		cmds, err := splitCommands(cfg.commands)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "redish: -commands: %v\n", err)
			return exitUsage
		}
		code, _ := s.runCommands(ctx, cmds)
		return code
	}
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return s.interactive(ctx)
	}
	return s.runScript(ctx, stdin)
}

// session runs commands on one connection and prints their replies.
type session struct {
	client *redis.Client
	stdout io.Writer
	stderr io.Writer
}

// runCommands runs the commands in order and returns exitFailure when any of
// them returned an error. It stops at "exit" or "quit" and then reports quit.
func (s *session) runCommands(ctx context.Context, cmds [][]string) (code int, quit bool) {
	for _, cmd := range cmds {
		if isExit(cmd) {
			return code, true
		}
		if err := s.exec(ctx, cmd); err != nil {
			if ctx.Err() != nil {
				return exitInterrupted, true
			}
			code = exitFailure
		}
	}
	return code, false
}

// runScript runs the commands read line by line from r (a pipe or a file).
func (s *session) runScript(ctx context.Context, r io.Reader) int {
	code := exitOK
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for sc.Scan() {
		cmds, err := splitCommands(sc.Text())
		if err != nil {
			_, _ = fmt.Fprintf(s.stderr, "(error) %v\n", err)
			code = exitFailure
			continue
		}
		c, quit := s.runCommands(ctx, cmds)
		if c != exitOK {
			code = c
		}
		if quit {
			return code
		}
	}
	if err := sc.Err(); err != nil {
		_, _ = fmt.Fprintf(s.stderr, "redish: reading standard input: %v\n", err)
		return exitFailure
	}
	return code
}

// interactive reads commands from the terminal until "exit", "quit", Ctrl-D,
// or Ctrl-C on an empty line. Command errors are printed but do not change
// the exit code.
func (s *session) interactive(ctx context.Context) int {
	rl, err := readline.New("> ")
	if err != nil {
		_, _ = fmt.Fprintf(s.stderr, "redish: %v\n", err)
		return exitFailure
	}
	defer func() { _ = rl.Close() }()

	for {
		line, err := rl.Readline()
		switch {
		case errors.Is(err, readline.ErrInterrupt):
			if strings.TrimSpace(line) == "" {
				return exitOK
			}
			continue
		case errors.Is(err, io.EOF):
			return exitOK
		case err != nil:
			_, _ = fmt.Fprintf(s.stderr, "redish: reading input: %v\n", err)
			return exitFailure
		}

		cmds, err := splitCommands(line)
		if err != nil {
			_, _ = fmt.Fprintf(s.stderr, "(error) %v\n", err)
			continue
		}
		if code, quit := s.runCommands(ctx, cmds); quit {
			if code == exitInterrupted {
				return code
			}
			return exitOK
		}
	}
}

// exec runs one command and prints its reply to stdout, or its error to
// stderr. A nil reply (e.g. GET of a missing key) prints "nil" and is not an
// error.
func (s *session) exec(ctx context.Context, cmd []string) error {
	args := make([]any, len(cmd))
	for i, a := range cmd {
		args[i] = a
	}
	reply, err := s.client.Do(ctx, args...).Result()
	switch {
	case errors.Is(err, redis.Nil):
		reply = nil
	case err != nil:
		if ctx.Err() == nil {
			_, _ = fmt.Fprintf(s.stderr, "(error) %v\n", err)
		}
		return err
	}
	return writeReply(s.stdout, reply)
}

func isExit(cmd []string) bool {
	return len(cmd) == 1 && (strings.EqualFold(cmd[0], "exit") || strings.EqualFold(cmd[0], "quit"))
}

// goRedisLogger sends the internal messages of go-redis (e.g. dial retries)
// to the debug log instead of printing them unconditionally to stderr.
type goRedisLogger struct{ logger *slog.Logger }

func (l goRedisLogger) Printf(ctx context.Context, format string, v ...any) {
	l.logger.DebugContext(ctx, "go-redis: "+fmt.Sprintf(format, v...))
}
