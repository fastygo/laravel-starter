package entity

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
)

// BindReport is the result of Bind() + live SQL schema drift inspection.
type BindReport struct {
	OK                bool                `json:"ok"`
	Engine            string              `json:"engine"`
	ModelName         string              `json:"model_name"`
	Version           int64               `json:"version"`
	Fingerprint       string              `json:"fingerprint"`
	StoredFingerprint *string             `json:"stored_fingerprint"`
	MissingTables     []string            `json:"missing_tables"`
	MissingColumns    map[string][]string `json:"missing_columns"`
	DriftReasons      []string            `json:"drift_reasons"`
}

// ListParams controls filtering, search, sorting, and pagination.
type ListParams struct {
	Limit   int
	Offset  int
	Status  string
	Search  string
	OrderBy string
	Desc    bool
}

// ListResult is a paginated collection response.
type ListResult struct {
	Collection string           `json:"collection"`
	Total      int              `json:"total"`
	Limit      int              `json:"limit"`
	Offset     int              `json:"offset"`
	Items      []map[string]any `json:"items"`
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewULID generates a monotonic uppercase Crockford Base32 ULID string.
func NewULID() string {
	ms := uint64(time.Now().UTC().UnixMilli())
	var rnd [10]byte
	_, _ = rand.Read(rnd[:])
	var out [26]byte
	out[0] = crockford[(ms>>45)&31]
	out[1] = crockford[(ms>>40)&31]
	out[2] = crockford[(ms>>35)&31]
	out[3] = crockford[(ms>>30)&31]
	out[4] = crockford[(ms>>25)&31]
	out[5] = crockford[(ms>>20)&31]
	out[6] = crockford[(ms>>15)&31]
	out[7] = crockford[(ms>>10)&31]
	out[8] = crockford[(ms>>5)&31]
	out[9] = crockford[ms&31]
	out[10] = crockford[(rnd[0]>>3)&31]
	out[11] = crockford[((rnd[0]&7)<<2)|(rnd[1]>>6)]
	out[12] = crockford[(rnd[1]>>1)&31]
	out[13] = crockford[((rnd[1]&1)<<4)|(rnd[2]>>4)]
	out[14] = crockford[((rnd[2]&15)<<1)|(rnd[3]>>7)]
	out[15] = crockford[(rnd[3]>>2)&31]
	out[16] = crockford[((rnd[3]&3)<<3)|(rnd[4]>>5)]
	out[17] = crockford[rnd[4]&31]
	out[18] = crockford[(rnd[5]>>3)&31]
	out[19] = crockford[((rnd[5]&7)<<2)|(rnd[6]>>6)]
	out[20] = crockford[(rnd[6]>>1)&31]
	out[21] = crockford[((rnd[6]&1)<<4)|(rnd[7]>>4)]
	out[22] = crockford[((rnd[7]&15)<<1)|(rnd[8]>>7)]
	out[23] = crockford[(rnd[8]>>2)&31]
	out[24] = crockford[((rnd[8]&3)<<3)|(rnd[9]>>5)]
	out[25] = crockford[rnd[9]&31]
	return string(out[:])
}

// NowUTC returns the current UTC instant in Entity v3 canonical format.
func NowUTC() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05Z")
}

// ActiveEngine detects whether the default DB connection is SQLite or PostgreSQL.
func ActiveEngine(ctx context.Context) Engine {
	// Probe sqlite_master: succeeds on SQLite, fails on PostgreSQL.
	if _, err := db.Select[struct{ Name string }](ctx, "SELECT name FROM sqlite_master LIMIT 1"); err == nil {
		return EngineSQLite
	}
	return EnginePostgres
}

// Migrate applies the full Entity v3 DDL and writes the canonical fingerprint to _entity_meta.
func Migrate(ctx context.Context, loaded *LoadedModel) error {
	engine := ActiveEngine(ctx)
	proj, err := Project(&loaded.Model, engine)
	if err != nil {
		return fmt.Errorf("entity DDL projection failed: %w", err)
	}
	if engine == EngineSQLite {
		if _, err := db.Exec(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
			return err
		}
	}
	for _, stmt := range proj.Statements() {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("entity DDL failed: %w", err)
		}
	}
	if _, err := db.Exec(ctx, EntityMetaDDL(engine)); err != nil {
		return err
	}
	modelJSON, err := CanonicalJSON(loaded.Raw)
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM "_entity_meta" WHERE id = 1`); err != nil {
		return err
	}
	_, err = db.Exec(
		ctx,
		`INSERT INTO "_entity_meta" (id, model_name, version, fingerprint, model_json, applied_at) VALUES (1, ?, ?, ?, ?, ?)`,
		loaded.Model.Name, loaded.Model.Version, loaded.Fingerprint, string(modelJSON), NowUTC(),
	)
	return err
}

// Bind inspects _entity_meta and live SQL tables/columns to detect any schema drift.
func Bind(ctx context.Context, loaded *LoadedModel) (*BindReport, error) {
	engine := ActiveEngine(ctx)
	report := &BindReport{
		Engine:         string(engine),
		ModelName:      loaded.Model.Name,
		Version:        loaded.Model.Version,
		Fingerprint:    loaded.Fingerprint,
		MissingTables:  []string{},
		MissingColumns: map[string][]string{},
		DriftReasons:   []string{},
	}

	type fpRow struct {
		Fingerprint string `db:"fingerprint"`
	}
	fpRows, err := db.Select[fpRow](ctx, `SELECT fingerprint FROM "_entity_meta" WHERE id = 1`)
	if err != nil {
		report.DriftReasons = append(report.DriftReasons, "_entity_meta table is missing")
	} else if len(fpRows) == 0 {
		report.DriftReasons = append(report.DriftReasons, "_entity_meta row id=1 is missing")
	} else {
		fp := fpRows[0].Fingerprint
		report.StoredFingerprint = &fp
		if fp != loaded.Fingerprint {
			report.DriftReasons = append(report.DriftReasons, fmt.Sprintf("fingerprint mismatch: db has %s, model expects %s", fp, loaded.Fingerprint))
		}
	}

	liveTables, err := listLiveTables(ctx, engine)
	if err != nil {
		return nil, err
	}

	for i := range loaded.Model.Collections {
		c := &loaded.Model.Collections[i]
		table := c.TableName()
		if !liveTables[table] {
			report.MissingTables = append(report.MissingTables, table)
			report.DriftReasons = append(report.DriftReasons, fmt.Sprintf("missing table '%s'", table))
			continue
		}
		liveCols, err := listLiveColumns(ctx, engine, table)
		if err != nil {
			return nil, err
		}
		expected := []string{"id"}
		for j := range c.Fields {
			f := &c.Fields[j]
			if f.Type == "manyToMany" {
				jt := SnakeCase(f.Through)
				if !liveTables[jt] {
					report.MissingTables = append(report.MissingTables, jt)
					report.DriftReasons = append(report.DriftReasons, fmt.Sprintf("missing join table '%s'", jt))
				}
				continue
			}
			expected = append(expected, f.ColumnName())
		}
		if c.Timestamps {
			expected = append(expected, "created_at", "updated_at")
		}
		if c.Versioned {
			expected = append(expected, "version")
		}
		var missing []string
		for _, col := range expected {
			if !liveCols[col] {
				missing = append(missing, col)
			}
		}
		if len(missing) > 0 {
			report.MissingColumns[table] = missing
			report.DriftReasons = append(report.DriftReasons, fmt.Sprintf("table '%s' missing columns: %s", table, strings.Join(missing, ", ")))
		}
	}

	report.OK = len(report.DriftReasons) == 0
	return report, nil
}

func listLiveTables(ctx context.Context, engine Engine) (map[string]bool, error) {
	type nameRow struct {
		Name string `db:"name"`
	}
	query := "SELECT name FROM sqlite_master WHERE type = 'table'"
	if engine == EnginePostgres {
		query = "SELECT table_name AS name FROM information_schema.tables WHERE table_schema = current_schema()"
	}
	rows, err := db.Select[nameRow](ctx, query)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.Name] = true
	}
	return out, nil
}

func listLiveColumns(ctx context.Context, engine Engine, table string) (map[string]bool, error) {
	type colRow struct {
		Name string `db:"name"`
	}
	var rows []colRow
	var err error
	if engine == EngineSQLite {
		rows, err = db.Select[colRow](ctx, fmt.Sprintf("PRAGMA table_info(%q)", table))
	} else {
		rows, err = db.Select[colRow](ctx, "SELECT column_name AS name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = ?", table)
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.Name] = true
	}
	return out, nil
}

// Count returns the row count of collection.
func Count(ctx context.Context, c *Collection) (int, error) {
	return db.Table(c.TableName()).Count(ctx)
}

func loadJoins(ctx context.Context, c *Collection, sourceID string) (map[string][]any, error) {
	out := make(map[string][]any)
	type joinRow struct {
		TargetID any `db:"target_id"`
	}
	for i := range c.Fields {
		f := &c.Fields[i]
		if f.Type != "manyToMany" {
			continue
		}
		rows, err := db.Select[joinRow](ctx, fmt.Sprintf("SELECT target_id FROM %q WHERE source_id = ? ORDER BY target_id ASC", SnakeCase(f.Through)), sourceID)
		if err != nil {
			return nil, err
		}
		ids := make([]any, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, normalizeSQLVal(r.TargetID))
		}
		out[f.WireName()] = ids
	}
	return out, nil
}

func normalizeSQLVal(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case int32:
		return int64(x)
	case int16:
		return int64(x)
	case int:
		return int64(x)
	default:
		return v
	}
}

func toWireRecord(c *Collection, row map[string]any, joins map[string][]any) map[string]any {
	out := make(map[string]any, len(c.Fields)+4)
	if id, ok := row["id"]; ok {
		out["id"] = normalizeSQLVal(id)
	}
	for i := range c.Fields {
		f := &c.Fields[i]
		wire := f.WireName()
		if f.Type == "manyToMany" {
			if ids, ok := joins[wire]; ok {
				out[wire] = ids
			} else {
				out[wire] = []any{}
			}
			continue
		}
		raw := normalizeSQLVal(row[f.ColumnName()])
		if raw == nil {
			out[wire] = nil
			continue
		}
		switch f.Type {
		case "boolean":
			if n, ok := toInt64(raw); ok {
				out[wire] = n != 0
			} else if b, ok := raw.(bool); ok {
				out[wire] = b
			} else {
				out[wire] = false
			}
		case "json":
			if s, ok := raw.(string); ok {
				if parsed, err := ParsePortableJSON([]byte(s)); err == nil {
					out[wire] = parsed
				} else {
					var fallback any
					if json.Unmarshal([]byte(s), &fallback) == nil {
						out[wire] = fallback
					} else {
						out[wire] = s
					}
				}
			} else {
				out[wire] = raw
			}
		default:
			out[wire] = raw
		}
	}
	if c.Timestamps {
		if v, ok := row["created_at"]; ok {
			out["createdAt"] = normalizeSQLVal(v)
		}
		if v, ok := row["updated_at"]; ok {
			out["updatedAt"] = normalizeSQLVal(v)
		}
	}
	if c.Versioned {
		if v, ok := row["version"]; ok {
			out["version"] = normalizeSQLVal(v)
		}
	}
	return out
}

// List returns paginated records from collection.
func List(ctx context.Context, c *Collection, params ListParams) (*ListResult, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var qb strings.Builder
	qb.WriteString(fmt.Sprintf("SELECT * FROM %q", c.TableName()))
	var args []any
	if params.Status != "" {
		for i := range c.Fields {
			if c.Fields[i].ColumnName() == "status" {
				qb.WriteString(" WHERE status = ?")
				args = append(args, params.Status)
				break
			}
		}
	}
	orderCol := "id"
	orderDir := "ASC"
	if params.OrderBy != "" {
		orderCol = SnakeCase(params.OrderBy)
		if params.Desc {
			orderDir = "DESC"
		}
	} else if c.Timestamps {
		orderCol = "created_at"
		orderDir = "DESC"
	}
	qb.WriteString(fmt.Sprintf(" ORDER BY %q %s", orderCol, orderDir))

	rawRows, err := queryMaps(ctx, qb.String(), args...)
	if err != nil {
		return nil, err
	}

	needle := strings.ToLower(strings.TrimSpace(params.Search))
	filtered := make([]map[string]any, 0, len(rawRows))
	for _, r := range rawRows {
		if needle != "" {
			matched := false
			for _, v := range r {
				if strings.Contains(strings.ToLower(fmt.Sprint(normalizeSQLVal(v))), needle) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		filtered = append(filtered, r)
	}

	total := len(filtered)
	start := params.Offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	items := make([]map[string]any, 0, end-start)
	for _, r := range filtered[start:end] {
		idStr := fmt.Sprint(normalizeSQLVal(r["id"]))
		joins, err := loadJoins(ctx, c, idStr)
		if err != nil {
			return nil, err
		}
		items = append(items, toWireRecord(c, r, joins))
	}
	return &ListResult{
		Collection: c.Name,
		Total:      total,
		Limit:      limit,
		Offset:     params.Offset,
		Items:      items,
	}, nil
}

// Get fetches one record by ID.
func Get(ctx context.Context, c *Collection, id string) (map[string]any, error) {
	rows, err := queryMaps(ctx, fmt.Sprintf("SELECT * FROM %q WHERE id = ? LIMIT 1", c.TableName()), id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	joins, err := loadJoins(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return toWireRecord(c, rows[0], joins), nil
}

// FindBy fetches the first record where column = value.
func FindBy(ctx context.Context, c *Collection, column, value string) (map[string]any, error) {
	rows, err := queryMaps(ctx, fmt.Sprintf("SELECT * FROM %q WHERE %q = ? LIMIT 1", c.TableName(), SnakeCase(column)), value)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	id := fmt.Sprint(normalizeSQLVal(rows[0]["id"]))
	joins, err := loadJoins(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return toWireRecord(c, rows[0], joins), nil
}

// GetSingleton fetches the single row of a singleton collection.
func GetSingleton(ctx context.Context, c *Collection) (map[string]any, error) {
	rows, err := queryMaps(ctx, fmt.Sprintf("SELECT * FROM %q LIMIT 1", c.TableName()))
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	id := fmt.Sprint(normalizeSQLVal(rows[0]["id"]))
	joins, err := loadJoins(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return toWireRecord(c, rows[0], joins), nil
}

// Create validates and inserts a new record into collection.
func Create(ctx context.Context, loaded *LoadedModel, c *Collection, input map[string]any) (map[string]any, error) {
	validated, err := ValidateRecord(&loaded.Model, c, input, WriteCreate)
	if err != nil {
		return nil, err
	}
	id := NewULID()
	now := NowUTC()
	vals := db.Values{"id": id}
	for k, v := range validated.Columns {
		vals[k] = v
	}
	if c.Timestamps {
		vals["created_at"] = now
		vals["updated_at"] = now
	}
	if c.Versioned {
		vals["version"] = int64(1)
	}
	if err := db.Table(c.TableName()).Insert(ctx, vals); err != nil {
		return nil, fmt.Errorf("insert failed: %w", err)
	}
	for jt, tids := range validated.Joins {
		for _, tid := range tids {
			if err := db.Table(jt).Insert(ctx, db.Values{"source_id": id, "target_id": tid}); err != nil {
				return nil, fmt.Errorf("join insert failed: %w", err)
			}
		}
	}
	return Get(ctx, c, id)
}

// ErrVersionConflict is returned when optimistic locking fails on a versioned collection.
var ErrVersionConflict = errors.New("version conflict")

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("record not found")

// Patch validates and partially updates a record with optional optimistic version check.
func Patch(ctx context.Context, loaded *LoadedModel, c *Collection, id string, input map[string]any, expectedVersion *int64) (map[string]any, error) {
	existing, err := Get(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrNotFound
	}
	curVer, _ := toInt64(existing["version"])
	if curVer == 0 {
		curVer = 1
	}
	if c.Versioned && expectedVersion != nil && *expectedVersion != curVer {
		return nil, fmt.Errorf("%w: expected %d, current is %d", ErrVersionConflict, *expectedVersion, curVer)
	}
	validated, err := ValidateRecord(&loaded.Model, c, input, WritePatch)
	if err != nil {
		return nil, err
	}
	vals := db.Values{}
	for k, v := range validated.Columns {
		vals[k] = v
	}
	if c.Timestamps {
		vals["updated_at"] = NowUTC()
	}
	if c.Versioned {
		vals["version"] = curVer + 1
	}
	if len(vals) > 0 {
		q := db.Table(c.TableName()).Where("id", "=", id)
		if c.Versioned {
			q = q.Where("version", "=", curVer)
		}
		n, err := q.Update(ctx, vals)
		if err != nil {
			return nil, fmt.Errorf("update failed: %w", err)
		}
		if n == 0 {
			return nil, ErrVersionConflict
		}
	}
	for jt, tids := range validated.Joins {
		if _, err := db.Table(jt).Where("source_id", "=", id).Delete(ctx); err != nil {
			return nil, err
		}
		for _, tid := range tids {
			if err := db.Table(jt).Insert(ctx, db.Values{"source_id": id, "target_id": tid}); err != nil {
				return nil, err
			}
		}
	}
	return Get(ctx, c, id)
}

// Delete deletes a record by ID.
func Delete(ctx context.Context, c *Collection, id string) (bool, error) {
	n, err := db.Table(c.TableName()).Where("id", "=", id).Delete(ctx)
	return n > 0, err
}


func bindPlaceholders(ctx context.Context, query string) string {
	if ActiveEngine(ctx) != EnginePostgres {
		return query
	}
	var b strings.Builder
	n := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteString(fmt.Sprintf("$%d", n))
			n++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func queryMaps(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	rows, err := db.From(ctx).QueryContext(ctx, bindPlaceholders(ctx, query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, col := range cols {
			m[col] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
