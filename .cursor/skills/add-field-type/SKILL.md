---
name: add-field-type
description: Add a new admin form field type (validation, storage, input markup). Use when existing field kinds (text, email, url, textarea, markdown, number, money, select, relation, relation_many, boolean, date, datetime, image, file, slug, json, color) do not fit.
---

# Add a field type

Example: `phone`.

1. `internal/admin/schema.go`: add `Phone FieldType = "phone"` and put it in `FieldTypes`.
2. `internal/admin/values.go`, `func check(f Field, text string)`: validate and normalise,
   returning `(value, "")` or `(nil, message)`, e.g. keep digits, `+`, spaces; reject other
   characters (validation messages come from the dictionary, `dict.T("validation.…")`). How an
   empty value is stored (`""` or `NULL`) is decided in `Coerce`.
3. `resources/views/admin/field.html`: map the kind to an input, or give it an input type in
   `site.InputType` (`internal/site/render.go`: `case "phone": return "tel"`).
4. Content types pick it up automatically (`/admin/types` lists `FieldTypes`). For public
   rendering of content records, add a branch in `resources/views/content/show.html` if needed.
5. Unit test in `internal/admin/admin_test.go` (valid and invalid input), then `make verify`.
