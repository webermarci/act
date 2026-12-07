package act_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func writeSchemaFixture(t *testing.T, name, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestValidateValue(t *testing.T) {
	schema := writeSchemaFixture(t, "schema.json", `{
		"type": "object",
		"properties": {
			"name": {"type": "string"},
			"count": {"type": "integer"}
		},
		"required": ["name", "count"]
	}`)

	type input struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	if err := act.ValidateValue(schema, input{
		Name:  "hello",
		Count: 42,
	}); err != nil {
		t.Fatal(err)
	}

	err := act.ValidateValue(schema, map[string]any{
		"name":  "hello",
		"count": "invalid",
	})

	requireErrorIs(t, err, act.ErrSchemaValidation)
}

func TestValidateJSON(t *testing.T) {
	schema := writeSchemaFixture(t, "schema.json", `{"type":"string"}`)
	valid := writeSchemaFixture(t, "valid.json", `"hello"`)
	invalid := writeSchemaFixture(t, "invalid.json", `42`)

	if err := act.ValidateJSON(schema, valid); err != nil {
		t.Fatal(err)
	}

	err := act.ValidateJSON(schema, invalid)
	requireErrorIs(t, err, act.ErrSchemaValidation)
}

func TestInvalidSchema(t *testing.T) {
	schema := writeSchemaFixture(t, "schema.json", `{"type":"invalid"}`)

	if _, err := act.LoadSchema(schema); err == nil {
		t.Fatal("invalid schema loaded successfully")
	}

	err := act.ValidateValue(schema, "hello")
	if err == nil {
		t.Fatal("expected schema compilation error")
	}

	if errors.Is(err, act.ErrSchemaValidation) {
		t.Fatal("schema compilation error classified as data validation error")
	}
}

func TestMissingJSONFile(t *testing.T) {
	schema := writeSchemaFixture(t, "schema.json", `{"type":"string"}`)
	missing := filepath.Join(t.TempDir(), "missing.json")

	err := act.ValidateJSON(schema, missing)
	requireErrorIs(t, err, os.ErrNotExist)

	if errors.Is(err, act.ErrSchemaValidation) {
		t.Fatal("file error classified as validation error")
	}
}

func TestInvalidJSONSyntax(t *testing.T) {
	schema := writeSchemaFixture(t, "schema.json", `{"type":"string"}`)
	data := writeSchemaFixture(t, "data.json", `{`)

	err := act.ValidateJSON(schema, data)
	requireErrorIs(t, err, act.ErrInvalidInput)

	if errors.Is(err, act.ErrSchemaValidation) {
		t.Fatal("JSON decoding error classified as validation error")
	}
}
