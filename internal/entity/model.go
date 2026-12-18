package entity

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	entitydoc "app/entity"
)

// SchemaURI is the Entity v3 identifier.
const SchemaURI = "urn:smarty-cab:entity:3"

// Model is a validated Entity v3 application model.
type Model struct {
	Schema      string       `json:"$schema,omitempty"`
	Version     int64        `json:"version"`
	Name        string       `json:"name"`
	Collections []Collection `json:"collections"`
}

// Collection maps 1:1 to a SQL table.
type Collection struct {
	Name       string  `json:"name"`
	Title      string  `json:"title,omitempty"`
	IDStrategy string  `json:"idStrategy"`
	Timestamps bool    `json:"timestamps,omitempty"`
	Versioned  bool    `json:"versioned,omitempty"`
	Singleton  bool    `json:"singleton,omitempty"`
	Fields     []Field `json:"fields"`
	Indexes    []Index `json:"indexes,omitempty"`
}

// Field maps 1:1 to a SQL column (or join table for manyToMany).
type Field struct {
	Name          string       `json:"name"`
	Title         string       `json:"title,omitempty"`
	Type          string       `json:"type"`
	Required      bool         `json:"required,omitempty"`
	Nullable      bool         `json:"nullable,omitempty"`
	Unique        bool         `json:"unique,omitempty"`
	Default       any          `json:"default,omitempty"`
	HasDefault    bool         `json:"-"`
	Format        string       `json:"format,omitempty"`
	MinLength     *int64       `json:"minLength,omitempty"`
	MaxLength     *int64       `json:"maxLength,omitempty"`
	Minimum       *int64       `json:"minimum,omitempty"`
	Maximum       *int64       `json:"maximum,omitempty"`
	Precision     *int64       `json:"precision,omitempty"`
	Scale         *int64       `json:"scale,omitempty"`
	Currency      string       `json:"currency,omitempty"`
	CurrencyField string       `json:"currencyField,omitempty"`
	Options       []EnumOption `json:"options,omitempty"`
	Schema        any          `json:"schema,omitempty"`
	Target        string       `json:"target,omitempty"`
	ForeignKey    string       `json:"foreignKey,omitempty"`
	OnDelete      string       `json:"onDelete,omitempty"`
	Through       string       `json:"through,omitempty"`
}

// EnumOption is one allowed value of an enum field.
type EnumOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// Index declares a SQL index on logical field names.
type Index struct {
	Fields []string `json:"fields"`
	Unique bool     `json:"unique,omitempty"`
}

// LoadedModel holds a validated Entity v3 model, its raw portable JSON, and its canonical fingerprint v3.
type LoadedModel struct {
	Model       Model
	Raw         map[string]any
	Fingerprint string
}

var (
	embeddedOnce  sync.Once
	embeddedCache *LoadedModel
)

// EmbeddedModel returns the validated, fingerprinted starter-cms.entity.json model.
func EmbeddedModel() *LoadedModel {
	embeddedOnce.Do(func() {
		m, err := LoadModelJSON(entitydoc.StarterCMSJSON)
		if err != nil {
			panic("embedded starter-cms.entity.json is invalid: " + err.Error())
		}
		embeddedCache = m
	})
	return embeddedCache
}

// LoadModelJSON parses, validates, and computes the canonical fingerprint v3 for an Entity v3 document.
func LoadModelJSON(src []byte) (*LoadedModel, error) {
	rawAny, err := ParsePortableJSON(src)
	if err != nil {
		return nil, err
	}
	raw, ok := rawAny.(map[string]any)
	if !ok {
		return nil, errors.New("model must be a JSON object")
	}
	var m Model
	if err := json.Unmarshal(src, &m); err != nil {
		return nil, fmt.Errorf("invalid model JSON: %w", err)
	}
	// Preserve exact portable int64 defaults and HasDefault flags from raw JSON.
	if rawCols, ok := raw["collections"].([]any); ok {
		for ci, rc := range rawCols {
			rcObj, _ := rc.(map[string]any)
			rawFields, _ := rcObj["fields"].([]any)
			for fi, rf := range rawFields {
				rfObj, _ := rf.(map[string]any)
				if defVal, exists := rfObj["default"]; exists && ci < len(m.Collections) && fi < len(m.Collections[ci].Fields) {
					m.Collections[ci].Fields[fi].HasDefault = true
					m.Collections[ci].Fields[fi].Default = defVal
				}
				if schVal, exists := rfObj["schema"]; exists && ci < len(m.Collections) && fi < len(m.Collections[ci].Fields) {
					m.Collections[ci].Fields[fi].Schema = schVal
				}
			}
		}
	}
	if err := ValidateModel(&m); err != nil {
		return nil, err
	}
	fp, err := FingerprintRaw(raw)
	if err != nil {
		return nil, err
	}
	return &LoadedModel{Model: m, Raw: raw, Fingerprint: fp}, nil
}

// Collection looks up a collection by logical camelCase name or physical snake_case table name.
func (lm *LoadedModel) Collection(name string) *Collection {
	for i := range lm.Model.Collections {
		c := &lm.Model.Collections[i]
		if c.Name == name || SnakeCase(c.Name) == name {
			return c
		}
	}
	return nil
}

func (c *Collection) TableName() string { return SnakeCase(c.Name) }
func (c *Collection) DisplayTitle() string {
	if c.Title != "" {
		return c.Title
	}
	return c.Name
}

func (f *Field) WireName() string {
	if f.ForeignKey != "" {
		return f.ForeignKey
	}
	return f.Name
}
func (f *Field) ColumnName() string { return SnakeCase(f.WireName()) }
func (f *Field) DisplayTitle() string {
	if f.Title != "" {
		return f.Title
	}
	return f.Name
}

// SnakeCase maps Entity v3 camelCase identifiers to SQL snake_case.
func SnakeCase(name string) string {
	var b strings.Builder
	b.Grow(len(name) + 4)
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'A' && ch <= 'Z' {
			b.WriteByte('_')
			b.WriteByte(ch + ('a' - 'A'))
		} else {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isValidName(name string) bool {
	if len(name) == 0 || len(name) > 40 {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func reserveName(used map[string]bool, name string) error {
	sql := SnakeCase(name)
	if !isValidName(name) || len(sql) > 63 {
		return fmt.Errorf("invalid or overlong name: %s", name)
	}
	if sql == "oid" || sql == "rowid" {
		return fmt.Errorf("reserved SQL identifier: %s", name)
	}
	lower := strings.ToLower(name)
	if used[lower] {
		return fmt.Errorf("name collision: %s", name)
	}
	used[lower] = true
	return nil
}

func checkTablePrefix(name string) error {
	sql := SnakeCase(name)
	if strings.HasPrefix(sql, "pg_") || strings.HasPrefix(sql, "sqlite_") || strings.HasPrefix(sql, "entity_idx_") {
		return fmt.Errorf("reserved table prefix: %s", name)
	}
	return nil
}

func isCurrencyCode(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

// ValidateModel checks all Entity v3 semantic constraints.
func ValidateModel(m *Model) error {
	if m.Version != 3 {
		return fmt.Errorf("unsupported Entity version: %d", m.Version)
	}
	if m.Schema != "" && m.Schema != SchemaURI {
		return fmt.Errorf("unsupported $schema URI: %s", m.Schema)
	}
	if !isValidName(m.Name) {
		return fmt.Errorf("invalid model name: %s", m.Name)
	}
	if len(m.Collections) == 0 {
		return errors.New("model must declare at least one collection")
	}

	tableNames := map[string]bool{"prototype": true, "constructor": true}
	targets := make(map[string]bool, len(m.Collections))
	for i := range m.Collections {
		c := &m.Collections[i]
		if err := reserveName(tableNames, c.Name); err != nil {
			return err
		}
		if err := checkTablePrefix(c.Name); err != nil {
			return err
		}
		if c.IDStrategy != "ulid" && c.IDStrategy != "integer" {
			return fmt.Errorf("unsupported idStrategy: %s", c.IDStrategy)
		}
		targets[c.Name] = true
	}

	for i := range m.Collections {
		c := &m.Collections[i]
		used := map[string]bool{
			"prototype": true, "constructor": true,
			"id": true, "version": true, "createdat": true, "updatedat": true,
		}
		fieldsByName := make(map[string]*Field, len(c.Fields))
		for j := range c.Fields {
			fieldsByName[c.Fields[j].Name] = &c.Fields[j]
		}
		for j := range c.Fields {
			f := &c.Fields[j]
			if err := reserveName(used, f.Name); err != nil {
				return err
			}
			if f.Required && f.HasDefault {
				return fmt.Errorf("field %s.%s cannot have both required=true and default", c.Name, f.Name)
			}
			if f.Target != "" && !targets[f.Target] {
				return fmt.Errorf("unknown target: %s", f.Target)
			}
			switch f.Type {
			case "ulid", "string", "text", "boolean", "date", "datetime", "timestamp":
			case "integer":
				lo, hi := MinSafeInt, MaxSafeInt
				if f.Minimum != nil {
					lo = *f.Minimum
				}
				if f.Maximum != nil {
					hi = *f.Maximum
				}
				if lo > hi || lo < MinSafeInt || hi > MaxSafeInt {
					return fmt.Errorf("inverted bounds on %s.%s", c.Name, f.Name)
				}
			case "money":
				lo, hi := MinSafeInt, MaxSafeInt
				if f.Minimum != nil {
					lo = *f.Minimum
				}
				if f.Maximum != nil {
					hi = *f.Maximum
				}
				if lo > hi || lo < MinSafeInt || hi > MaxSafeInt {
					return fmt.Errorf("inverted bounds on %s.%s", c.Name, f.Name)
				}
				if (f.Currency != "") == (f.CurrencyField != "") {
					return fmt.Errorf("money field %s.%s needs exactly one of currency or currencyField", c.Name, f.Name)
				}
				if f.Currency != "" && !isCurrencyCode(f.Currency) {
					return fmt.Errorf("invalid currency: %s", f.Currency)
				}
				if f.CurrencyField != "" {
					cf := fieldsByName[f.CurrencyField]
					if cf == nil || cf.Type != "enum" || cf.Nullable || (!cf.Required && !cf.HasDefault) || len(cf.Options) == 0 {
						return fmt.Errorf("invalid currencyField: %s", f.CurrencyField)
					}
					for _, o := range cf.Options {
						if !isCurrencyCode(o.Value) {
							return fmt.Errorf("invalid currencyField option: %s", o.Value)
						}
					}
				}
			case "decimal":
				if f.Precision == nil || f.Scale == nil || *f.Precision < 1 || *f.Scale < 0 || *f.Scale > *f.Precision {
					return fmt.Errorf("invalid decimal precision/scale on %s.%s", c.Name, f.Name)
				}
			case "enum":
				if len(f.Options) == 0 {
					return errors.New("enum requires at least one option")
				}
				seen := map[string]bool{}
				for _, o := range f.Options {
					if strings.ContainsRune(o.Value, 0) || seen[o.Value] {
						return errors.New("duplicate or invalid enum option")
					}
					seen[o.Value] = true
				}
			case "json":
				if f.Unique {
					return errors.New("JSON uniqueness is not portable")
				}
			case "belongsTo":
				if f.ForeignKey == "" {
					return errors.New("belongsTo missing foreignKey")
				}
				if err := reserveName(used, f.ForeignKey); err != nil {
					return err
				}
				if f.OnDelete != "setNull" && f.OnDelete != "cascade" && f.OnDelete != "restrict" {
					return fmt.Errorf("invalid onDelete: %s", f.OnDelete)
				}
				if f.OnDelete == "setNull" && !f.Nullable {
					return errors.New("setNull requires nullable")
				}
			case "manyToMany":
				if f.Through == "" {
					return errors.New("manyToMany missing through")
				}
				if err := reserveName(tableNames, f.Through); err != nil {
					return err
				}
				if err := checkTablePrefix(f.Through); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported field type: %s", f.Type)
			}
			if f.HasDefault {
				if _, err := ValidateScalarValue(f, f.Default); err != nil {
					return fmt.Errorf("invalid default on %s.%s: %w", c.Name, f.Name, err)
				}
			}
		}
	}
	return nil
}

// FingerprintRaw computes the canonical Entity v3 fingerprint ("3:<sha256>") from raw portable JSON.
func FingerprintRaw(raw map[string]any) (string, error) {
	doc := cloneValue(raw).(map[string]any)
	delete(doc, "$schema")

	cols, ok := doc["collections"].([]any)
	if !ok {
		return "", errors.New("model missing collections")
	}
	for _, ci := range cols {
		cObj, ok := ci.(map[string]any)
		if !ok {
			return "", errors.New("collection must be object")
		}
		delete(cObj, "title")
		for _, k := range []string{"timestamps", "versioned", "singleton"} {
			if b, ok := cObj[k].(bool); ok && !b {
				delete(cObj, k)
			}
		}
		if idxs, ok := cObj["indexes"].([]any); ok {
			if len(idxs) == 0 {
				delete(cObj, "indexes")
			} else {
				for _, idx := range idxs {
					if idxObj, ok := idx.(map[string]any); ok {
						if b, ok := idxObj["unique"].(bool); ok && !b {
							delete(idxObj, "unique")
						}
					}
				}
				sort.Slice(idxs, func(i, j int) bool {
					return compareStringSlices(indexFieldsOf(idxs[i]), indexFieldsOf(idxs[j])) < 0
				})
			}
		}
		if fields, ok := cObj["fields"].([]any); ok {
			for _, fi := range fields {
				fObj, ok := fi.(map[string]any)
				if !ok {
					continue
				}
				delete(fObj, "title")
				for _, k := range []string{"required", "nullable", "unique"} {
					if b, ok := fObj[k].(bool); ok && !b {
						delete(fObj, k)
					}
				}
				if ml, ok := fObj["minLength"].(int64); ok && ml == 0 {
					delete(fObj, "minLength")
				}
				if opts, ok := fObj["options"].([]any); ok {
					for _, oi := range opts {
						if oObj, ok := oi.(map[string]any); ok {
							delete(oObj, "label")
						}
					}
					sort.Slice(opts, func(i, j int) bool {
						va, _ := opts[i].(map[string]any)["value"].(string)
						vb, _ := opts[j].(map[string]any)["value"].(string)
						return va < vb
					})
				}
			}
			sort.Slice(fields, func(i, j int) bool {
				na, _ := fields[i].(map[string]any)["name"].(string)
				nb, _ := fields[j].(map[string]any)["name"].(string)
				return na < nb
			})
		}
	}
	sort.Slice(cols, func(i, j int) bool {
		na, _ := cols[i].(map[string]any)["name"].(string)
		nb, _ := cols[j].(map[string]any)["name"].(string)
		return na < nb
	})

	hexHash, err := DigestJSON(doc)
	if err != nil {
		return "", err
	}
	return "3:" + hexHash, nil
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = cloneValue(val)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, val := range x {
			s[i] = cloneValue(val)
		}
		return s
	default:
		return v
	}
}

func indexFieldsOf(v any) []string {
	m, _ := v.(map[string]any)
	arr, _ := m["fields"].([]any)
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func compareStringSlices(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}
