package act

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func LoadSchema(path string) (map[string]any, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	document, err := jsonschema.UnmarshalJSON(file)
	if err != nil {
		return nil, fmt.Errorf("decode schema %q: %w", path, err)
	}

	schema, ok := document.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema %q must be a JSON object", path)
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(absolute, document); err != nil {
		return nil, err
	}
	if _, err := compiler.Compile(absolute); err != nil {
		return nil, err
	}

	return schema, nil
}

func ValidateJSON(schemaPath, dataPath string) error {
	value, err := readJSONFile(dataPath)
	if err != nil {
		return err
	}

	return validateValue(schemaPath, value)
}

func readJSONFile(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: decode JSON %q: %w", ErrInvalidInput, path, err)
	}

	return value, nil
}

func ValidateValue(schemaPath string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode JSON value: %w", err)
	}

	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("decode JSON value: %w", err)
	}

	return validateValue(schemaPath, document)
}

func compileSchema(path string) (*jsonschema.Schema, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	schema, err := jsonschema.NewCompiler().Compile(path)
	if err != nil {
		return nil, fmt.Errorf("compile schema %q: %w", path, err)
	}

	return schema, nil
}

func validateValue(schemaPath string, value any) error {
	schema, err := compileSchema(schemaPath)
	if err != nil {
		return err
	}

	return validateDocument(schema, value)
}

func validateDocument(schema *jsonschema.Schema, value any) error {
	if err := schema.Validate(value); err != nil {
		return fmt.Errorf("%w: %w", ErrSchemaValidation, err)
	}

	return nil
}

func (r Run) validateInput() error {
	var schema *jsonschema.Schema
	if r.config.Input != "" {
		if !filepath.IsLocal(r.config.Input) {
			return fmt.Errorf("invalid input schema path %q", r.config.Input)
		}

		var err error
		schema, err = compileSchema(filepath.Join(r.DefinitionDir(), r.config.Input))
		if err != nil {
			return err
		}
	}

	value, err := readJSONFile(filepath.Join(r.InputDir(), "input.json"))
	if errors.Is(err, os.ErrNotExist) {
		if schema == nil {
			return nil
		}
		return fmt.Errorf("%w: input.json is required: %w", ErrInvalidInput, err)
	}
	if err != nil {
		return err
	}
	if schema == nil {
		return nil
	}

	return validateDocument(schema, value)
}

func validateInteractionValue(schema map[string]any, value any) error {
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(noExternalSchemaLoader{})
	const uri = "urn:act:interaction"
	if err := compiler.AddResource(uri, schema); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	compiled, err := compiler.Compile(uri)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return err
	}
	return validateDocument(compiled, document)
}

type noExternalSchemaLoader struct{}

func (noExternalSchemaLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema resource not allowed: %s", url)
}
