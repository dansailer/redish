package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"
)

// defaultDialTimeout is go-redis's default, made explicit because it is a flag default.
const defaultDialTimeout = 5 * time.Second

// config holds the parsed command line.
type config struct {
	uri         string
	user        string
	password    string
	db          int
	tls         bool
	insecure    bool
	caCert      string
	logLevel    string
	timeout     time.Duration
	dialTimeout time.Duration
	commands    string
	version     bool

	dbSet bool     // -db was given explicitly, so it overrides the database of a URL
	args  []string // positional arguments: one command, e.g. "GET key"
}

func newFlagSet(cfg *config) *flag.FlagSet {
	fs := flag.NewFlagSet("redish", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // run prints errors and usage itself
	fs.StringVar(&cfg.uri, "uri", "localhost:6379", "Redis server: host:port, or a redis://, rediss:// or unix:// URL")
	fs.StringVar(&cfg.user, "user", "", "Username (Redis 6+ ACL). Overrides the user of a -uri URL")
	fs.StringVar(&cfg.password, "password", "", "Password. Visible in the process list, prefer the REDIS_PASSWORD environment variable")
	fs.IntVar(&cfg.db, "db", 0, "Database number. Overrides the database of a -uri URL")
	fs.BoolVar(&cfg.tls, "tls", false, "Use TLS (implied by a rediss:// URL and by -cacert)")
	fs.StringVar(&cfg.caCert, "cacert", "", "PEM file with CA certificates to trust for TLS instead of the system roots")
	fs.BoolVar(&cfg.insecure, "insecure", false, "Skip TLS certificate verification (unsafe, for testing only)")
	fs.DurationVar(&cfg.timeout, "timeout", 0, "Maximum wait for each reply, e.g. 5s or 2m. 0 means no limit, so blocking commands like BLPOP work")
	fs.DurationVar(&cfg.dialTimeout, "dialTimeout", defaultDialTimeout, "Maximum time to establish the connection (including TLS), e.g. 5s")
	fs.StringVar(&cfg.logLevel, "logLevel", "warn", "Log level: debug, info, warn or error")
	fs.StringVar(&cfg.commands, "commands", "", "Commands to run, separated by ';', e.g. \"SET k v;GET k\"")
	fs.BoolVar(&cfg.version, "version", false, "Print the version and exit")
	return fs
}

// parseArgs parses the command line. It returns flag.ErrHelp for -h and -help.
func parseArgs(args []string) (*config, error) {
	cfg := &config{}
	fs := newFlagSet(cfg)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "db" {
			cfg.dbSet = true
		}
	})
	if cfg.timeout < 0 || cfg.dialTimeout <= 0 {
		return nil, errors.New("-timeout must not be negative and -dialTimeout must be positive")
	}
	cfg.args = fs.Args()
	if cfg.commands != "" && len(cfg.args) > 0 {
		return nil, errors.New("use either -commands or a command as arguments, not both")
	}
	return cfg, nil
}

func printUsage(w io.Writer) {
	fs := newFlagSet(&config{})
	fs.SetOutput(w)
	_, _ = fmt.Fprint(w, "Usage of Redish - the redis-cli:\n\n"+
		"  redish [flags]                     interactive, or read commands from stdin\n"+
		"  redish [flags] -commands \"C1;C2\"   run commands separated by ';'\n"+
		"  redish [flags] COMMAND [ARG...]    run one command\n\n"+
		"Environment:\n  REDIS_PASSWORD  password, used when neither -password nor the -uri URL sets one\n\n"+
		"Flags:\n  -h, -help\n    \tPrint this help and exit\n")
	fs.PrintDefaults()
}

// redisOptions builds the client options. Precedence: explicit flags, then
// the -uri URL, then the REDIS_PASSWORD environment variable.
func (c *config) redisOptions(getenv func(string) string, logger *slog.Logger) (*redis.Options, error) {
	opts := &redis.Options{Addr: c.uri}
	if strings.Contains(c.uri, "://") {
		var err error
		if opts, err = redis.ParseURL(c.uri); err != nil {
			return nil, fmt.Errorf("invalid -uri: %w", err)
		}
	}
	if c.user != "" {
		opts.Username = c.user
	}
	if c.password != "" {
		opts.Password = c.password
	}
	if opts.Password == "" {
		opts.Password = getenv("REDIS_PASSWORD")
	}
	if c.dbSet {
		opts.DB = c.db
	}

	if (c.tls || c.caCert != "") && opts.TLSConfig == nil {
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if c.caCert != "" {
		pool, err := loadCertPool(c.caCert)
		if err != nil {
			return nil, err
		}
		opts.TLSConfig.RootCAs = pool
	}
	if c.insecure {
		if opts.TLSConfig == nil {
			logger.Warn("-insecure has no effect without TLS (-tls or a rediss:// URL)")
		} else {
			logger.Warn("TLS certificate verification is disabled (-insecure)")
			// #nosec G402 -- skipping verification is the documented purpose of -insecure.
			opts.TLSConfig.InsecureSkipVerify = true
		}
	}

	// A CLI session is one stateful connection: SELECT, MULTI/EXEC, WATCH and
	// CLIENT settings must apply to the following commands, so never spread
	// commands over a pool.
	opts.PoolSize = 1
	opts.DialTimeout = c.dialTimeout
	// By default no read deadline, like redis-cli: blocking commands
	// (BLPOP k 10, XREAD BLOCK, ...) must not fail after go-redis's default
	// of 3 seconds. Ctrl-C still aborts a command that waits too long.
	opts.ReadTimeout = -1
	if c.timeout > 0 {
		opts.ReadTimeout = c.timeout
	}
	// Never resend a command after a network error: it may already have been
	// executed (e.g. INCR or LPUSH), and the user can simply run it again.
	opts.MaxRetries = -1
	// https://github.com/redis/go-redis/issues/3536: do not send
	// CLIENT MAINT_NOTIFICATIONS ON, which some servers reject.
	opts.MaintNotificationsConfig = &maintnotifications.Config{Mode: maintnotifications.ModeDisabled}
	return opts, nil
}

func loadCertPool(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path) // #nosec G304 G703 -- the user names the CA file to read.
	if err != nil {
		return nil, fmt.Errorf("read -cacert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("read -cacert: no PEM certificates in %s", path)
	}
	return pool, nil
}

// newLogger logs to w at the given level. "fatal" and "panic" are accepted
// as aliases of "error" for compatibility with earlier versions.
func newLogger(w io.Writer, level string) *slog.Logger {
	lvl, known := slog.LevelWarn, true
	switch strings.ToLower(level) {
	case "debug", "trace":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn", "warning":
	case "error", "fatal", "panic":
		lvl = slog.LevelError
	default:
		known = false
	}
	logger := slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl}))
	if !known {
		logger.Warn("invalid log level, using warn", "logLevel", level)
	}
	return logger
}
