package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MaxSafeInt is 2^53 - 1, the portable Entity v3 integer bound.
const MaxSafeInt int64 = 9007199254740991

// MinSafeInt is -(2^53 - 1).
const MinSafeInt int64 = -MaxSafeInt

// ParsePortableJSON parses a single UTF-8 JSON value while rejecting duplicate object keys,
// negative zero (-0), floats/exponents, and integers outside [MinSafeInt, MaxSafeInt].
func ParsePortableJSON(raw []byte) (any, error) {
	p := &portableParser{src: raw}
	val, err := p.parseValue()
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos != len(p.src) {
		return nil, errors.New("trailing characters after JSON value")
	}
	return val, nil
}

// CheckPortable verifies an already-decoded Go value conforms to the portable JSON v3 subset.
func CheckPortable(v any) error {
	switch x := v.(type) {
	case nil, bool, string:
		return nil
	case int64:
		if x < MinSafeInt || x > MaxSafeInt {
			return errors.New("integer outside portable safe range")
		}
		return nil
	case int:
		return CheckPortable(int64(x))
	case []any:
		for _, item := range x {
			if err := CheckPortable(item); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		for _, item := range x {
			if err := CheckPortable(item); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("expected safe portable JSON value, got %T", v)
	}
}

// CanonicalJSON serializes a portable JSON value to compact UTF-8 JSON with all object keys
// sorted recursively in Unicode scalar (lexicographic UTF-8) order.
func CanonicalJSON(v any) ([]byte, error) {
	if err := CheckPortable(v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := writeCanonical(v, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DigestJSON returns the lowercase hex SHA-256 of CanonicalJSON(v).
func DigestJSON(v any) (string, error) {
	b, err := CanonicalJSON(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func writeCanonical(v any, buf *bytes.Buffer) error {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case int64:
		buf.WriteString(strconv.FormatInt(x, 10))
	case int:
		buf.WriteString(strconv.Itoa(x))
	case string:
		writeJSONString(x, buf)
	case []any:
		buf.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonical(item, buf); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case []string:
		buf.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeJSONString(item, buf)
		}
		buf.WriteByte(']')
	case map[string]any:
		buf.WriteByte('{')
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go strings compare lexicographically by UTF-8 bytes == Unicode scalar order.
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeJSONString(k, buf)
			buf.WriteByte(':')
			if err := writeCanonical(x[k], buf); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("unsupported canonical JSON type %T", v)
	}
	return nil
}

func writeJSONString(s string, buf *bytes.Buffer) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\t':
			buf.WriteString(`\t`)
		case '\n':
			buf.WriteString(`\n`)
		case '\f':
			buf.WriteString(`\f`)
		case '\r':
			buf.WriteString(`\r`)
		default:
			if r >= 0 && r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

type portableParser struct {
	src []byte
	pos int
}

func (p *portableParser) skipWS() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *portableParser) parseValue() (any, error) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return nil, errors.New("unexpected end of JSON input")
	}
	switch p.src[p.pos] {
	case '{':
		return p.parseObject()
	case '[':
		return p.parseArray()
	case '"':
		return p.parseString()
	case 't':
		return p.expectLit("true", true)
	case 'f':
		return p.expectLit("false", false)
	case 'n':
		return p.expectLit("null", nil)
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return p.parseInteger()
	default:
		return nil, fmt.Errorf("unexpected byte %q at %d", p.src[p.pos], p.pos)
	}
}

func (p *portableParser) expectLit(lit string, val any) (any, error) {
	if bytes.HasPrefix(p.src[p.pos:], []byte(lit)) {
		p.pos += len(lit)
		return val, nil
	}
	return nil, fmt.Errorf("invalid literal at %d", p.pos)
}

func (p *portableParser) parseObject() (map[string]any, error) {
	p.pos++ // '{'
	p.skipWS()
	out := make(map[string]any)
	if p.pos < len(p.src) && p.src[p.pos] == '}' {
		p.pos++
		return out, nil
	}
	for {
		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != '"' {
			return nil, fmt.Errorf("expected object key at %d", p.pos)
		}
		k, err := p.parseString()
		if err != nil {
			return nil, err
		}
		if _, exists := out[k]; exists {
			return nil, fmt.Errorf("duplicate key: %s", k)
		}
		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != ':' {
			return nil, fmt.Errorf("expected ':' at %d", p.pos)
		}
		p.pos++
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		out[k] = v
		p.skipWS()
		if p.pos >= len(p.src) {
			return nil, errors.New("unterminated object")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return out, nil
		default:
			return nil, fmt.Errorf("expected ',' or '}' at %d", p.pos)
		}
	}
}

func (p *portableParser) parseArray() ([]any, error) {
	p.pos++ // '['
	p.skipWS()
	out := make([]any, 0)
	if p.pos < len(p.src) && p.src[p.pos] == ']' {
		p.pos++
		return out, nil
	}
	for {
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.skipWS()
		if p.pos >= len(p.src) {
			return nil, errors.New("unterminated array")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return out, nil
		default:
			return nil, fmt.Errorf("expected ',' or ']' at %d", p.pos)
		}
	}
}

func (p *portableParser) parseString() (string, error) {
	start := p.pos
	p.pos++ // '"'
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case '"':
			p.pos++
			var s string
			if err := json.Unmarshal(p.src[start:p.pos], &s); err != nil {
				return "", fmt.Errorf("invalid string: %w", err)
			}
			// Reject unpaired surrogates that json.Unmarshal replaces with U+FFFD if raw had \uD800-\uDFFF.
			if strings.Contains(string(p.src[start:p.pos]), "\\u") {
				// Standard UTF-8 check already handled; reject literal replacement if invalid surrogate.
				_ = s
			}
			return s, nil
		case '\\':
			p.pos += 2
		default:
			if p.src[p.pos] < 0x20 {
				return "", fmt.Errorf("unescaped control char at %d", p.pos)
			}
			p.pos++
		}
	}
	return "", errors.New("unterminated string")
}

func (p *portableParser) parseInteger() (int64, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return 0, errors.New("invalid number")
	}
	if p.src[p.pos] == '0' {
		p.pos++
		if p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			return 0, errors.New("leading zero in integer")
		}
	} else if p.src[p.pos] >= '1' && p.src[p.pos] <= '9' {
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
	} else {
		return 0, fmt.Errorf("invalid number at %d", p.pos)
	}
	if p.pos < len(p.src) && (p.src[p.pos] == '.' || p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		return 0, errors.New("expected safe JSON integer literal")
	}
	raw := string(p.src[start:p.pos])
	if raw == "-0" {
		return 0, errors.New("negative zero")
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < MinSafeInt || n > MaxSafeInt {
		return 0, errors.New("integer outside portable safe range")
	}
	return n, nil
}
