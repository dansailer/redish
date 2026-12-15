package main

import (
	"reflect"
	"testing"
)

func TestSplitCommands(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  [][]string
	}{
		{"empty", "", nil},
		{"blank and separators only", " ; ;\t", nil},
		{"single command", "PING", [][]string{{"PING"}}},
		{"extra whitespace", "  SET   key\tvalue  ", [][]string{{"SET", "key", "value"}}},
		{"several commands", "SET k v;GET k; DEL k;", [][]string{{"SET", "k", "v"}, {"GET", "k"}, {"DEL", "k"}}},
		{"double quotes keep spaces", `SET k "hello world"`, [][]string{{"SET", "k", "hello world"}}},
		{"semicolon inside quotes", `SET k "a;b";GET k`, [][]string{{"SET", "k", "a;b"}, {"GET", "k"}}},
		{"single quotes are literal", `SET k 'a\nb'`, [][]string{{"SET", "k", `a\nb`}}},
		{"escaped single quote", `SET k 'it\'s'`, [][]string{{"SET", "k", "it's"}}},
		{"double quote escapes", `SET k "a\"b\\c\n\t\x41"`, [][]string{{"SET", "k", "a\"b\\c\n\tA"}}},
		{"invalid hex escape kept", `SET k "\xZZ"`, [][]string{{"SET", "k", `\xZZ`}}},
		{"empty argument", `SET k ""`, [][]string{{"SET", "k", ""}}},
		{"quotes join adjacent text", `SET k pre"fix"post`, [][]string{{"SET", "k", "prefixpost"}}},
		{"utf-8", "SET k grüezi", [][]string{{"SET", "k", "grüezi"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := splitCommands(tt.input)
			if err != nil {
				t.Fatalf("splitCommands(%q) error: %v", tt.input, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("splitCommands(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSplitCommandsUnterminatedQuote(t *testing.T) {
	for _, input := range []string{`SET k "abc`, `SET k 'abc`, `SET k "abc\"`} {
		if got, err := splitCommands(input); err == nil {
			t.Errorf("splitCommands(%q) = %q, want an error", input, got)
		}
	}
}
