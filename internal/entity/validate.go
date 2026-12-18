package entity

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// WriteMode distinguishes create (defaults applied, required enforced) from patch (partial).
type WriteMode int

const (
	WriteCreate WriteMode = iota
	WritePatch
)

// ValidatedWrite holds SQL-ready column values and manyToMany join assignments.
type ValidatedWrite struct {
	Columns map[string]any
	Joins   map[string][]any
}

// ValidateScalarValue checks a single scalar or JSON value and returns its SQL-ready form.
func ValidateScalarValue(f *Field, v any) (any, error) {
	if err := CheckPortable(v); err != nil {
		return nil, err
	}
	if v == nil {
		if f.Nullable {
			return nil, nil
		}
		return nil, fmt.Errorf("field '%s' cannot be null", f.WireName())
	}
	switch f.Type {
	case "ulid":
		s, ok := v.(string)
		if !ok || !IsValidULID(s) {
			return nil, fmt.Errorf("invalid ULID for '%s'", f.WireName())
		}
		return s, nil
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("expected boolean")
		}
		if b {
			return int64(1), nil
		}
		return int64(0), nil
	case "integer", "money":
		n, ok := toInt64(v)
		if !ok {
			return nil, errors.New("expected safe integer")
		}
		lo, hi := MinSafeInt, MaxSafeInt
		if f.Minimum != nil {
			lo = *f.Minimum
		}
		if f.Maximum != nil {
			hi = *f.Maximum
		}
		if n < lo || n > hi {
			return nil, fmt.Errorf("field '%s' value %d outside [%d, %d]", f.WireName(), n, lo, hi)
		}
		return n, nil
	case "string", "text":
		s, ok := v.(string)
		if !ok {
			return nil, errors.New("expected string")
		}
		if strings.ContainsRune(s, 0) {
			return nil, errors.New("string cannot contain NUL")
		}
		n := int64(utf8.RuneCountInString(s))
		minL := int64(0)
		if f.MinLength != nil {
			minL = *f.MinLength
		}
		if n < minL {
			return nil, fmt.Errorf("field '%s' shorter than minLength %d", f.WireName(), minL)
		}
		if f.MaxLength != nil && n > *f.MaxLength {
			return nil, fmt.Errorf("field '%s' longer than maxLength %d", f.WireName(), *f.MaxLength)
		}
		return s, nil
	case "enum":
		s, ok := v.(string)
		if !ok {
			return nil, errors.New("expected enum string")
		}
		for _, o := range f.Options {
			if o.Value == s {
				return s, nil
			}
		}
		return nil, fmt.Errorf("unknown enum option '%s' for '%s'", s, f.WireName())
	case "decimal":
		s, ok := v.(string)
		if !ok {
			return nil, errors.New("expected decimal string")
		}
		prec, scale := 18, 0
		if f.Precision != nil {
			prec = int(*f.Precision)
		}
		if f.Scale != nil {
			scale = int(*f.Scale)
		}
		if err := validateDecimal(s, prec, scale); err != nil {
			return nil, err
		}
		return s, nil
	case "date":
		s, ok := v.(string)
		if !ok || !isValidDate(s) {
			return nil, fmt.Errorf("invalid date for '%s'", f.WireName())
		}
		return s, nil
	case "datetime":
		s, ok := v.(string)
		if !ok || !isValidDatetime(s) {
			return nil, fmt.Errorf("invalid datetime for '%s'", f.WireName())
		}
		return s, nil
	case "timestamp":
		s, ok := v.(string)
		if !ok || !isValidTimestamp(s) {
			return nil, fmt.Errorf("invalid timestamp for '%s'", f.WireName())
		}
		return s, nil
	case "json":
		if f.Schema != nil {
			if err := validateJSONValue(f.Schema, v); err != nil {
				return nil, err
			}
		}
		b, err := CanonicalJSON(v)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	default:
		return nil, fmt.Errorf("unsupported scalar type: %s", f.Type)
	}
}

// ValidateRecord validates a create or patch map against collection.
func ValidateRecord(m *Model, c *Collection, input map[string]any, mode WriteMode) (*ValidatedWrite, error) {
	strategies := make(map[string]string, len(m.Collections))
	for i := range m.Collections {
		strategies[m.Collections[i].Name] = m.Collections[i].IDStrategy
	}
	pending := make(map[string]any, len(input))
	for k, v := range input {
		pending[k] = v
	}
	out := &ValidatedWrite{
		Columns: make(map[string]any),
		Joins:   make(map[string][]any),
	}

	for i := range c.Fields {
		f := &c.Fields[i]
		wire := f.WireName()
		colName := f.ColumnName()

		var val any
		var provided bool
		if v, ok := pending[wire]; ok {
			val, provided = v, true
			delete(pending, wire)
		} else if v, ok := pending[colName]; ok {
			val, provided = v, true
			delete(pending, colName)
		}

		if !provided {
			if mode == WritePatch {
				continue
			}
			if f.Required {
				return nil, fmt.Errorf("missing required field: %s", wire)
			}
			if f.HasDefault {
				val = f.Default
			} else if f.Type == "manyToMany" {
				val = []any{}
			} else if f.Nullable {
				val = nil
			} else {
				return nil, fmt.Errorf("missing field without default: %s", wire)
			}
		}

		switch f.Type {
		case "manyToMany":
			arr, ok := val.([]any)
			if !ok {
				return nil, fmt.Errorf("expected array for '%s'", wire)
			}
			strat := strategies[f.Target]
			seen := make(map[string]bool, len(arr))
			for _, item := range arr {
				if err := validateID(strat, item); err != nil {
					return nil, err
				}
				key := fmt.Sprint(item)
				if seen[key] {
					return nil, fmt.Errorf("duplicate ID in '%s'", wire)
				}
				seen[key] = true
			}
			out.Joins[SnakeCase(f.Through)] = arr
		case "belongsTo":
			if val == nil {
				if !f.Nullable {
					return nil, fmt.Errorf("field '%s' cannot be null", wire)
				}
				out.Columns[colName] = nil
			} else {
				if err := validateID(strategies[f.Target], val); err != nil {
					return nil, err
				}
				out.Columns[colName] = val
			}
		default:
			sv, err := ValidateScalarValue(f, val)
			if err != nil {
				return nil, err
			}
			out.Columns[colName] = sv
		}
	}

	if len(pending) > 0 {
		extras := make([]string, 0, len(pending))
		for k := range pending {
			extras = append(extras, k)
		}
		return nil, fmt.Errorf("unknown or system fields: %s", strings.Join(extras, ", "))
	}
	return out, nil
}

func validateID(strategy string, v any) error {
	if err := CheckPortable(v); err != nil {
		return err
	}
	if strategy == "integer" {
		n, ok := toInt64(v)
		if !ok || n <= 0 || n > MaxSafeInt {
			return errors.New("expected positive integer ID")
		}
		return nil
	}
	s, ok := v.(string)
	if !ok || !IsValidULID(s) {
		return fmt.Errorf("invalid ULID: %v", v)
	}
	return nil
}

// IsValidULID checks Crockford Base32 ULID syntax.
func IsValidULID(s string) bool {
	if len(s) != 26 || s[0] < '0' || s[0] > '7' {
		return false
	}
	for i := 1; i < 26; i++ {
		c := s[i]
		ok := (c >= '0' && c <= '9') ||
			(c >= 'A' && c <= 'H') ||
			c == 'J' || c == 'K' || c == 'M' || c == 'N' ||
			(c >= 'P' && c <= 'T') ||
			(c >= 'V' && c <= 'Z')
		if !ok {
			return false
		}
	}
	return true
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	default:
		return 0, false
	}
}

func validateDecimal(s string, precision, scale int) error {
	if s == "" || strings.ContainsRune(s, 0) {
		return errors.New("empty decimal")
	}
	neg := strings.HasPrefix(s, "-")
	body := strings.TrimPrefix(s, "-")
	whole, frac, hasDot := strings.Cut(body, ".")
	if hasDot && scale == 0 {
		return errors.New("decimal with scale=0 cannot have fractional part")
	}
	if !hasDot && scale > 0 {
		return fmt.Errorf("decimal requires %d fractional digits", scale)
	}
	if whole == "" || !allDigits(whole) {
		return errors.New("invalid decimal integer part")
	}
	if len(whole) > 1 && whole[0] == '0' {
		return errors.New("extra leading zero in decimal")
	}
	if hasDot && (len(frac) != scale || !allDigits(frac)) {
		return errors.New("invalid decimal fractional part")
	}
	sigWhole := strings.TrimLeft(whole, "0")
	if len(sigWhole) > precision-scale {
		return errors.New("decimal overflow")
	}
	if neg && sigWhole == "" && strings.Trim(frac, "0") == "" {
		return errors.New("negative zero decimal")
	}
	return nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}

func isValidDatetime(s string) bool {
	if len(s) != 16 {
		return false
	}
	t, err := time.Parse("2006-01-02T15:04", s)
	return err == nil && t.Format("2006-01-02T15:04") == s
}

func isValidTimestamp(s string) bool {
	if len(s) != 20 {
		return false
	}
	t, err := time.Parse("2006-01-02T15:04:05Z", s)
	return err == nil && t.Format("2006-01-02T15:04:05Z") == s
}

func isValidIPv4(s string) bool {
	if strings.ContainsAny(s, "\r\n") {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') || !allDigits(p) {
			return false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n > 255 {
			return false
		}
	}
	return true
}

func validateJSONValue(schema any, v any) error {
	obj, ok := schema.(map[string]any)
	if !ok {
		return nil
	}
	if ty, ok := obj["type"].(string); ok {
		matched := false
		switch ty {
		case "object":
			_, matched = v.(map[string]any)
		case "array":
			_, matched = v.([]any)
		case "string":
			_, matched = v.(string)
		case "integer":
			_, matched = toInt64(v)
		case "boolean":
			_, matched = v.(bool)
		case "null":
			matched = v == nil
		}
		if !matched {
			return fmt.Errorf("JSON value does not match type '%s'", ty)
		}
	}
	if s, ok := v.(string); ok {
		n := int64(utf8.RuneCountInString(s))
		if minL, ok := toInt64(obj["minLength"]); ok && n < minL {
			return errors.New("JSON string shorter than minLength")
		}
		if maxL, ok := toInt64(obj["maxLength"]); ok && n > maxL {
			return errors.New("JSON string longer than maxLength")
		}
		if obj["format"] == "ipv4" && !isValidIPv4(s) {
			return errors.New("invalid ipv4 in JSON string")
		}
	}
	if n, ok := toInt64(v); ok {
		if minV, ok := toInt64(obj["minimum"]); ok && n < minV {
			return errors.New("JSON integer below minimum")
		}
		if maxV, ok := toInt64(obj["maximum"]); ok && n > maxV {
			return errors.New("JSON integer above maximum")
		}
	}
	if arr, ok := v.([]any); ok {
		if minI, ok := toInt64(obj["minItems"]); ok && int64(len(arr)) < minI {
			return errors.New("JSON array shorter than minItems")
		}
		if maxI, ok := toInt64(obj["maxItems"]); ok && int64(len(arr)) > maxI {
			return errors.New("JSON array longer than maxItems")
		}
		if itemSchema, ok := obj["items"]; ok {
			for _, item := range arr {
				if err := validateJSONValue(itemSchema, item); err != nil {
					return err
				}
			}
		}
	}
	if m, ok := v.(map[string]any); ok {
		if req, ok := obj["required"].([]any); ok {
			for _, rk := range req {
				if k, ok := rk.(string); ok {
					if _, present := m[k]; !present {
						return fmt.Errorf("missing required JSON property '%s'", k)
					}
				}
			}
		}
		props, _ := obj["properties"].(map[string]any)
		allowExtra := true
		if ap, ok := obj["additionalProperties"].(bool); ok {
			allowExtra = ap
		}
		for k, val := range m {
			if child, ok := props[k]; ok {
				if err := validateJSONValue(child, val); err != nil {
					return err
				}
			} else if !allowExtra {
				return fmt.Errorf("unexpected JSON property '%s'", k)
			}
		}
	}
	return nil
}
