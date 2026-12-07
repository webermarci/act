package act_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func requireErrorIs(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("expected error %v, got %v", want, err)
	}
}

func requireFileContent(t *testing.T, path, want string) {
	t.Helper()

	if got := string(readTestFile(t, path)); got != want {
		t.Fatalf("%s: got %q, want %q", path, got, want)
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func writeTestState(t *testing.T, path string, state any) {
	t.Helper()

	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}
