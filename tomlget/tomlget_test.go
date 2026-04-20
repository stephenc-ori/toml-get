package tomlget_test

import (
	"strings"
	"testing"

	"github.com/stephenc-ori/toml-get/tomlget"
)

const sampleTOML = `
title   = "TOML Example"
version = 1
score   = 9.5
active  = true

[database]
host = "localhost"
port = 5432

[owner]
name = "Alice"

[[servers]]
name = "web"
ip   = "10.0.0.1"

[[servers]]
name = "db"
ip   = "10.0.0.2"
`

// dottedKeysTOML has keys whose names contain literal dots and spaces.
// BurntSushi/toml stores quoted TOML keys verbatim in the map.
const dottedKeysTOML = `
"key.with.dot" = "dotted"
"has space"    = "spaced"

["section.name"]
value = 42

[outer]
"inner.key" = "nested-dotted"
`

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		input  string
		errMsg string
	}{
		{
			name:  "valid TOML",
			input: `key = "value"`,
		},
		{
			name:  "empty document",
			input: ``,
		},
		{
			name:   "invalid TOML",
			input:  `not valid toml !!!`,
			errMsg: "parse toml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := tomlget.Parse(strings.NewReader(tt.input))
			if tt.errMsg != "" {
				if err == nil {
					t.Fatalf("Parse() expected error containing %q, got nil", tt.errMsg)
				}

				if !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Parse() error = %q, want containing %q", err.Error(), tt.errMsg)
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse() unexpected error: %v", err)
			}
		})
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	data, err := tomlget.Parse(strings.NewReader(sampleTOML))
	if err != nil {
		t.Fatalf("parse sample: %v", err)
	}

	tests := []struct {
		name  string
		path  string
		want  any
		found bool
	}{
		{
			name:  "root",
			path:  ".",
			found: true,
			// want is the whole map; just check found
		},
		{
			name:  "top-level string",
			path:  "title",
			want:  "TOML Example",
			found: true,
		},
		{
			name:  "top-level int",
			path:  "version",
			want:  int64(1),
			found: true,
		},
		{
			name:  "top-level float",
			path:  "score",
			want:  float64(9.5),
			found: true,
		},
		{
			name:  "top-level bool",
			path:  "active",
			want:  true,
			found: true,
		},
		{
			name:  "nested string",
			path:  "database.host",
			want:  "localhost",
			found: true,
		},
		{
			name:  "nested int",
			path:  "database.port",
			want:  int64(5432),
			found: true,
		},
		{
			name:  "array index 0",
			path:  "servers[0].name",
			want:  "web",
			found: true,
		},
		{
			name:  "array index 1",
			path:  "servers[1].ip",
			want:  "10.0.0.2",
			found: true,
		},
		{
			name:  "array table as map",
			path:  "servers[0]",
			found: true,
			// want is a map; just check found
		},
		{
			name:  "missing top-level key",
			path:  "missing",
			found: false,
		},
		{
			name:  "missing nested key",
			path:  "database.missing",
			found: false,
		},
		{
			name:  "index on non-array",
			path:  "database[0]",
			found: false,
		},
		{
			name:  "out of bounds index",
			path:  "servers[9].name",
			found: false,
		},
		{
			name:  "empty path",
			path:  "",
			found: false,
		},
		{
			name:  "unclosed bracket",
			path:  "servers[0",
			found: false,
		},
		{
			name:  "non-numeric index",
			path:  "servers[abc].name",
			found: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tomlget.Get(data, tt.path)
			if ok != tt.found {
				t.Fatalf("Get(%q) found=%v, want %v", tt.path, ok, tt.found)
			}

			if tt.found && tt.want != nil && got != tt.want {
				t.Errorf("Get(%q) = %v (%T), want %v (%T)", tt.path, got, got, tt.want, tt.want)
			}
		})
	}
}

func TestGetFirst(t *testing.T) {
	t.Parallel()

	data, err := tomlget.Parse(strings.NewReader(sampleTOML))
	if err != nil {
		t.Fatalf("parse sample: %v", err)
	}

	tests := []struct {
		name  string
		paths []string
		want  any
		found bool
	}{
		{
			name:  "first path matches",
			paths: []string{"title", "version"},
			want:  "TOML Example",
			found: true,
		},
		{
			name:  "second path matches",
			paths: []string{"missing", "title"},
			want:  "TOML Example",
			found: true,
		},
		{
			name:  "third path matches",
			paths: []string{"missing", "also_missing", "active"},
			want:  true,
			found: true,
		},
		{
			name:  "no paths match",
			paths: []string{"missing", "also_missing"},
			found: false,
		},
		{
			name:  "empty path list",
			paths: []string{},
			found: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tomlget.GetFirst(data, tt.paths)
			if ok != tt.found {
				t.Fatalf("GetFirst(%v) found=%v, want %v", tt.paths, ok, tt.found)
			}

			if tt.found && tt.want != nil && got != tt.want {
				t.Errorf("GetFirst(%v) = %v, want %v", tt.paths, got, tt.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		value  any
		format string
		want   string
		errMsg string
	}{
		// raw format
		{
			name:   "raw string",
			value:  "hello world",
			format: tomlget.FormatRaw,
			want:   "hello world",
		},
		{
			name:   "raw int64",
			value:  int64(42),
			format: tomlget.FormatRaw,
			want:   "42",
		},
		{
			name:   "raw float64",
			value:  float64(3.14),
			format: tomlget.FormatRaw,
			want:   "3.14",
		},
		{
			name:   "raw bool true",
			value:  true,
			format: tomlget.FormatRaw,
			want:   "true",
		},
		{
			name:   "raw bool false",
			value:  false,
			format: tomlget.FormatRaw,
			want:   "false",
		},
		{
			name:   "raw map falls back to JSON",
			value:  map[string]any{"k": "v"},
			format: tomlget.FormatRaw,
			want:   "{\n  \"k\": \"v\"\n}",
		},

		// json format
		{
			name:   "json string",
			value:  "hello",
			format: tomlget.FormatJSON,
			want:   `"hello"`,
		},
		{
			name:   "json int64",
			value:  int64(99),
			format: tomlget.FormatJSON,
			want:   "99",
		},
		{
			name:   "json bool",
			value:  false,
			format: tomlget.FormatJSON,
			want:   "false",
		},
		{
			name:   "json map",
			value:  map[string]any{"x": int64(1)},
			format: tomlget.FormatJSON,
			want:   "{\n  \"x\": 1\n}",
		},

		// toml format
		{
			name:   "toml string",
			value:  "hello",
			format: tomlget.FormatTOML,
			want:   `"hello"`,
		},
		{
			name:   "toml int64",
			value:  int64(7),
			format: tomlget.FormatTOML,
			want:   "7",
		},
		{
			name:   "toml float whole number",
			value:  float64(3),
			format: tomlget.FormatTOML,
			want:   "3.0",
		},
		{
			name:   "toml float fractional",
			value:  float64(1.5),
			format: tomlget.FormatTOML,
			want:   "1.5",
		},
		{
			name:   "toml bool",
			value:  true,
			format: tomlget.FormatTOML,
			want:   "true",
		},

		// unknown format
		{
			name:   "unknown format",
			value:  "x",
			format: "xml",
			errMsg: "unknown format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tomlget.Format(tt.value, tt.format)
			if tt.errMsg != "" {
				if err == nil {
					t.Fatalf("Format() expected error containing %q, got nil", tt.errMsg)
				}

				if !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Format() error = %q, want containing %q", err.Error(), tt.errMsg)
				}

				return
			}

			if err != nil {
				t.Fatalf("Format() unexpected error: %v", err)
			}

			if got != tt.want {
				t.Errorf("Format() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetQuotedPaths(t *testing.T) {
	t.Parallel()

	data, err := tomlget.Parse(strings.NewReader(dottedKeysTOML))
	if err != nil {
		t.Fatalf("parse dotted keys TOML: %v", err)
	}

	tests := []struct {
		name  string
		path  string
		want  any
		found bool
	}{
		{
			name:  "basic-quoted top-level dotted key",
			path:  `"key.with.dot"`,
			want:  "dotted",
			found: true,
		},
		{
			name:  "literal-quoted top-level dotted key",
			path:  `'key.with.dot'`,
			want:  "dotted",
			found: true,
		},
		{
			name:  "basic-quoted key with space",
			path:  `"has space"`,
			want:  "spaced",
			found: true,
		},
		{
			name:  "literal-quoted key with space",
			path:  `'has space'`,
			want:  "spaced",
			found: true,
		},
		{
			name:  "basic-quoted section name",
			path:  `"section.name".value`,
			want:  int64(42),
			found: true,
		},
		{
			name:  "bare key then basic-quoted nested key",
			path:  `outer."inner.key"`,
			want:  "nested-dotted",
			found: true,
		},
		{
			name:  "bare key then literal-quoted nested key",
			path:  `outer.'inner.key'`,
			want:  "nested-dotted",
			found: true,
		},
		{
			name:  "basic-quoted escape: \\n in key",
			path:  "\"nl\\nkey\"", // path: "nl\nkey" — key with newline char
			found: false,          // no such key in data; tests escape parsing without error
		},
		{
			name:  "unclosed basic quote",
			path:  `"unclosed`,
			found: false,
		},
		{
			name:  "unclosed literal quote",
			path:  `'unclosed`,
			found: false,
		},
		{
			name:  "invalid escape sequence",
			path:  `"\q"`,
			found: false,
		},
		{
			name:  "dot-only path still finds bare key",
			path:  `outer`,
			found: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tomlget.Get(data, tt.path)
			if ok != tt.found {
				t.Fatalf("Get(%q) found=%v, want %v", tt.path, ok, tt.found)
			}

			if tt.found && tt.want != nil && got != tt.want {
				t.Errorf("Get(%q) = %v (%T), want %v (%T)", tt.path, got, got, tt.want, tt.want)
			}
		})
	}
}
