// Package tomlget provides path-based value extraction from TOML data.
package tomlget

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Output format constants.
const (
	FormatRaw  = "raw"
	FormatTOML = "toml"
	FormatJSON = "json"
)

type segment struct {
	key   string
	index int
	isIdx bool
}

// Parse reads TOML from r and returns the parsed data as a map.
func Parse(r io.Reader) (map[string]any, error) {
	var data map[string]any

	if _, err := toml.NewDecoder(r).Decode(&data); err != nil {
		return nil, fmt.Errorf("parse toml: %w", err)
	}

	return data, nil
}

// GetFirst tries each path in order and returns the value from the first matching path.
func GetFirst(data map[string]any, paths []string) (any, bool) {
	for _, path := range paths {
		v, ok := Get(data, path)
		if ok {
			return v, true
		}
	}

	return nil, false
}

// Get extracts the value at path from data.
//
// Path syntax:
//   - "."            → root document (the whole map)
//   - "key"          → top-level key
//   - "a.b.c"        → nested keys
//   - "a[0].b"       → array index with bracket notation
func Get(data map[string]any, path string) (any, bool) {
	if path == "." {
		return data, true
	}

	segs, err := parsePath(path)
	if err != nil {
		return nil, false
	}

	var current any = data

	for _, seg := range segs {
		if seg.isIdx {
			item, ok := sliceIndex(current, seg.index)
			if !ok {
				return nil, false
			}

			current = item

			continue
		}

		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}

		current, ok = m[seg.key]
		if !ok {
			return nil, false
		}
	}

	return current, true
}

// Format serialises v according to format (raw, toml, json).
func Format(v any, format string) (string, error) {
	switch format {
	case FormatJSON:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal json: %w", err)
		}

		return string(b), nil

	case FormatTOML:
		return formatTOML(v)

	case FormatRaw:
		return formatRaw(v)

	default:
		return "", fmt.Errorf("unknown format %q; use raw, toml, or json", format)
	}
}

func formatRaw(v any) (string, error) {
	switch val := v.(type) {
	case string:
		return val, nil

	case int64:
		return strconv.FormatInt(val, 10), nil

	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), nil

	case bool:
		return strconv.FormatBool(val), nil

	case time.Time:
		return val.Format(time.RFC3339Nano), nil

	default:
		b, err := json.MarshalIndent(val, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal raw value: %w", err)
		}

		return string(b), nil
	}
}

func formatTOML(v any) (string, error) {
	switch val := v.(type) {
	case map[string]any:
		var buf bytes.Buffer

		if err := toml.NewEncoder(&buf).Encode(val); err != nil {
			return "", fmt.Errorf("encode toml: %w", err)
		}

		return strings.TrimRight(buf.String(), "\n"), nil

	case string:
		return fmt.Sprintf("%q", val), nil

	case int64:
		return strconv.FormatInt(val, 10), nil

	case float64:
		s := strconv.FormatFloat(val, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}

		return s, nil

	case bool:
		return strconv.FormatBool(val), nil

	case time.Time:
		return val.Format(time.RFC3339Nano), nil

	case []any:
		// Encode via a wrapper key, then strip the key prefix.
		var buf bytes.Buffer

		if err := toml.NewEncoder(&buf).Encode(map[string]any{"v": val}); err != nil {
			return "", fmt.Errorf("encode toml array: %w", err)
		}

		s := strings.TrimPrefix(buf.String(), "v = ")
		s = strings.TrimRight(s, "\n")

		return s, nil

	default:
		return fmt.Sprintf("%v", v), nil
	}
}

// sliceIndex retrieves element i from v, which may be []any or []map[string]any.
// BurntSushi/toml encodes TOML arrays of tables as []map[string]any.
func sliceIndex(v any, i int) (any, bool) {
	switch arr := v.(type) {
	case []any:
		if i < 0 || i >= len(arr) {
			return nil, false
		}

		return arr[i], true

	case []map[string]any:
		if i < 0 || i >= len(arr) {
			return nil, false
		}

		return arr[i], true

	default:
		return nil, false
	}
}

// parsePath splits a path string into segments.
//
// Keys may be bare (a-z, A-Z, 0-9, -, _), TOML basic-quoted ("key"),
// or TOML literal-quoted ('key'). Segments are separated by dots.
// Array indices use bracket notation: servers[0].host
//
// Examples:
//
//	servers[0].host          → bare segments + index
//	"key.with.dot"           → literal key containing a dot
//	a."b.c".d                → mix of bare and quoted
//	'literal\key'            → literal-quoted (no escape processing)
func parsePath(path string) ([]segment, error) {
	if path == "" {
		return nil, fmt.Errorf("empty path")
	}

	var segs []segment

	i := 0

	for i < len(path) {
		var (
			key string
			n   int
			err error
		)

		switch path[i] {
		case '[':
			j := strings.IndexByte(path[i:], ']')
			if j < 0 {
				return nil, fmt.Errorf("unclosed '[' in path %q", path)
			}

			idxStr := path[i+1 : i+j]

			idx, idxErr := strconv.Atoi(idxStr)
			if idxErr != nil {
				return nil, fmt.Errorf("invalid index %q in path %q: %w", idxStr, path, idxErr)
			}

			segs = append(segs, segment{index: idx, isIdx: true})
			i += j + 1

			if i < len(path) && path[i] == '.' {
				i++
			}

			continue

		case '"':
			key, n, err = parseBasicQuotedKey(path[i:])
			if err != nil {
				return nil, fmt.Errorf("invalid quoted key in path %q: %w", path, err)
			}

			i += n

		case '\'':
			key, n, err = parseLiteralQuotedKey(path[i:])
			if err != nil {
				return nil, fmt.Errorf("invalid quoted key in path %q: %w", path, err)
			}

			i += n

		default:
			// Bare key: stop at . [ " '
			j := strings.IndexAny(path[i:], `.['"`)

			if j < 0 {
				key = path[i:]
				i = len(path)
			} else {
				key = path[i : i+j]
				i += j
			}

			if key == "" {
				return nil, fmt.Errorf("empty key segment in path %q", path)
			}
		}

		segs = append(segs, segment{key: key})

		if i < len(path) && path[i] == '.' {
			i++
		}
	}

	return segs, nil
}

// parseBasicQuotedKey parses a TOML basic string key starting at s[0] == '"'.
// Supports the same escape sequences as TOML: \b \t \n \f \r \" \\ \uXXXX \UXXXXXXXX.
// Returns the unescaped key, bytes consumed (including both quotes), and any error.
func parseBasicQuotedKey(s string) (string, int, error) {
	var buf strings.Builder

	i := 1 // skip opening "

	for i < len(s) {
		if s[i] == '"' {
			return buf.String(), i + 1, nil
		}

		if s[i] != '\\' {
			buf.WriteByte(s[i])
			i++

			continue
		}

		// Escape sequence — need at least one more byte.
		if i+1 >= len(s) {
			return "", 0, fmt.Errorf("incomplete escape sequence")
		}

		i++ // skip backslash

		switch s[i] {
		case 'b':
			buf.WriteByte('\b')
		case 't':
			buf.WriteByte('\t')
		case 'n':
			buf.WriteByte('\n')
		case 'f':
			buf.WriteByte('\f')
		case 'r':
			buf.WriteByte('\r')
		case '"':
			buf.WriteByte('"')
		case '\\':
			buf.WriteByte('\\')
		case 'u':
			if i+4 >= len(s) {
				return "", 0, fmt.Errorf(`incomplete \u escape`)
			}

			r, hexErr := parseHexRune(s[i+1 : i+5])
			if hexErr != nil {
				return "", 0, fmt.Errorf(`invalid \u escape: %w`, hexErr)
			}

			buf.WriteRune(r)

			i += 4 // skip 4 hex digits; outer i++ handles the 'u'

		case 'U':
			if i+8 >= len(s) {
				return "", 0, fmt.Errorf(`incomplete \U escape`)
			}

			r, hexErr := parseHexRune(s[i+1 : i+9])
			if hexErr != nil {
				return "", 0, fmt.Errorf(`invalid \U escape: %w`, hexErr)
			}

			buf.WriteRune(r)

			i += 8 // skip 8 hex digits; outer i++ handles the 'U'

		default:
			return "", 0, fmt.Errorf("invalid escape sequence '\\%c'", s[i])
		}

		i++
	}

	return "", 0, fmt.Errorf(`unclosed '"' in key`)
}

// parseLiteralQuotedKey parses a TOML literal string key; s[0] must be a single quote.
// No escape processing — content is taken verbatim.
// Returns the key, bytes consumed (including both quotes), and any error.
func parseLiteralQuotedKey(s string) (string, int, error) {
	j := strings.IndexByte(s[1:], '\'')
	if j < 0 {
		return "", 0, fmt.Errorf(`unclosed "'" in key`)
	}

	return s[1 : j+1], j + 2, nil
}

// parseHexRune converts a hex string to a rune, validating it is a valid Unicode scalar.
func parseHexRune(s string) (rune, error) {
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid hex %q: %w", s, err)
	}

	r := rune(n)
	if !utf8.ValidRune(r) {
		return 0, fmt.Errorf("invalid Unicode code point U+%04X", n)
	}

	return r, nil
}
