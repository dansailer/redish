package main

import (
	"fmt"
	"strconv"
	"strings"
)

// splitCommands splits input into commands separated by ';' and each command
// into arguments separated by whitespace, like redis-cli does.
//
// Double quotes group text into one argument and support the escapes \", \\,
// \n, \r, \t and \xHH. Single quotes group text literally; only \' is an
// escape. ';' and whitespace inside quotes are part of the argument, and ""
// is an empty argument.
func splitCommands(input string) ([][]string, error) {
	var (
		cmds  [][]string
		args  []string
		arg   strings.Builder
		inArg bool
	)
	endArg := func() {
		if inArg {
			args = append(args, arg.String())
			arg.Reset()
			inArg = false
		}
	}
	endCmd := func() {
		endArg()
		if len(args) > 0 {
			cmds = append(cmds, args)
			args = nil
		}
	}

	for i := 0; i < len(input); i++ {
		switch c := input[i]; c {
		case ';':
			endCmd()
		case ' ', '\t', '\n', '\r':
			endArg()
		case '"', '\'':
			end, err := readQuoted(input, i, &arg)
			if err != nil {
				return nil, err
			}
			inArg = true
			i = end
		default:
			inArg = true
			arg.WriteByte(c)
		}
	}
	endCmd()
	return cmds, nil
}

// readQuoted appends the quoted text that starts at s[start] to b and returns
// the index of the closing quote.
func readQuoted(s string, start int, b *strings.Builder) (int, error) {
	quote := s[start]
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == quote:
			return i, nil
		case c != '\\' || i+1 == len(s):
			b.WriteByte(c)
		case quote == '\'':
			if s[i+1] == '\'' {
				i++
			}
			b.WriteByte(s[i])
		default:
			i++
			switch n := s[i]; n {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'x':
				if i+2 < len(s) {
					if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
						b.WriteByte(byte(v))
						i += 2
						continue
					}
				}
				b.WriteString(`\x`)
			default: // \\, \" and any other escaped character stand for themselves
				b.WriteByte(n)
			}
		}
	}
	return 0, fmt.Errorf("unterminated %c quote", quote)
}
