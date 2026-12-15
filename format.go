package main

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// writeReply prints a reply, one value per line. Elements of a top-level
// array are printed flush left, nested arrays are indented by two spaces per
// level. A map (RESP3, e.g. HGETALL) is printed as key and value lines sorted
// by key, which matches the RESP2 output of the same command.
func writeReply(w io.Writer, reply any) error {
	var b strings.Builder
	switch v := reply.(type) {
	case []any:
		writeList(&b, v, 0)
	case map[any]any:
		writeMap(&b, v, 0)
	default:
		writeLine(&b, v, 0)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeList(b *strings.Builder, items []any, depth int) {
	for _, item := range items {
		writeValue(b, item, depth)
	}
}

func writeMap(b *strings.Builder, m map[any]any, depth int) {
	keys := make([]any, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b any) int { return strings.Compare(formatScalar(a), formatScalar(b)) })
	for _, k := range keys {
		writeLine(b, k, depth)
		writeValue(b, m[k], depth)
	}
}

func writeValue(b *strings.Builder, v any, depth int) {
	switch v := v.(type) {
	case []any:
		writeList(b, v, depth+1)
	case map[any]any:
		writeMap(b, v, depth+1)
	default:
		writeLine(b, v, depth)
	}
}

func writeLine(b *strings.Builder, v any, depth int) {
	b.WriteString(strings.Repeat("  ", depth))
	b.WriteString(formatScalar(v))
	b.WriteByte('\n')
}

func formatScalar(v any) string {
	switch v := v.(type) {
	case nil:
		return "nil"
	case string:
		return v
	case []byte:
		return string(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case *big.Int:
		return v.String()
	case error:
		var redisErr redis.Error
		if errors.As(v, &redisErr) {
			return "(error) " + redisErr.Error()
		}
		return "(error) " + v.Error()
	default:
		return fmt.Sprint(v)
	}
}
