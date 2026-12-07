package act_test

import (
	"strings"
	"testing"

	"github.com/webermarci/act"
)

func TestParseConfig(t *testing.T) {
	const definition = `steps:
  Build:
    exec: echo hello
`

	config, err := act.ParseConfig(strings.NewReader(definition))
	if err != nil {
		t.Fatal(err)
	}

	if len(config.Steps) != 1 || config.Steps["Build"].Exec != "echo hello" {
		t.Fatalf("unexpected config: %+v", config)
	}
}

func TestParseConfigRejectsInvalidWorkflow(t *testing.T) {
	tests := []struct {
		name       string
		definition string
		want       string
	}{
		{
			name: "reserved step ID",
			definition: `steps:
  Task: {exec: echo}`,
			want: "task is reserved",
		},
		{
			name: "case collision",
			definition: `steps:
  Build: {exec: echo}
  build: {exec: echo}`,
			want: "differ only in case",
		},
		{
			name: "unknown YAML field",
			definition: `steps:
  build: {exec: echo, dependencies: []}`,
			want: "dependencies",
		},
		{
			name: "multiple documents",
			definition: `steps:
  build: {exec: echo}
---
{}`,
			want: "multiple YAML documents",
		},
		{
			name: "unknown dependency",
			definition: `steps:
  build: {exec: echo, depends_on: [missing]}`,
			want: "unknown dependency",
		},
		{
			name: "duplicate dependency",
			definition: `steps:
  first: {exec: echo}
  next: {exec: echo, depends_on: [first, first]}`,
			want: "duplicate dependency",
		},
		{
			name: "cycle",
			definition: `steps:
  first: {exec: echo, depends_on: [next]}
  next: {exec: echo, depends_on: [first]}`,
			want: "dependency cycle",
		},
		{
			name: "unknown output",
			definition: `steps:
  build: {exec: echo}
output: [missing]`,
			want: "unknown output step",
		},
		{
			name: "duplicate output",
			definition: `steps:
  build: {exec: echo}
output: [build, build]`,
			want: "duplicate output step",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := act.ParseConfig(strings.NewReader(test.definition))

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ParseConfig: got %v, want error containing %q", err, test.want)
			}
		})
	}
}
