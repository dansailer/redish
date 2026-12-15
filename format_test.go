package main

import (
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestWriteReply(t *testing.T) {
	tests := []struct {
		name  string
		reply any
		want  string
	}{
		{"status", "OK", "OK\n"},
		{"bulk string", "hello world", "hello world\n"},
		{"bytes", []byte("raw"), "raw\n"},
		{"integer", int64(42), "42\n"},
		{"nil", nil, "nil\n"},
		{"double", 3.5, "3.5\n"},
		{"double infinity", math.Inf(1), "+Inf\n"},
		{"boolean", true, "true\n"},
		{"big number", new(big.Int).Lsh(big.NewInt(1), 70), "1180591620717411303424\n"},
		{"flat array", []any{"a", int64(1), nil}, "a\n1\nnil\n"},
		{"empty array", []any{}, ""},
		{"nested array", []any{"0", []any{"k1", "k2", []any{"x"}}}, "0\n  k1\n  k2\n    x\n"},
		{"map sorted by key", map[any]any{"f2": "v2", "f1": "v1"}, "f1\nv1\nf2\nv2\n"},
		{"map with nested array", map[any]any{"k": []any{"a", "b"}}, "k\n  a\n  b\n"},
		{"error inside array", []any{"OK", redis.ErrClosed, errors.New("boom")}, "OK\n(error) redis: client is closed\n(error) boom\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			if err := writeReply(&b, tt.reply); err != nil {
				t.Fatal(err)
			}
			if b.String() != tt.want {
				t.Errorf("writeReply(%#v) = %q, want %q", tt.reply, b.String(), tt.want)
			}
		})
	}
}
