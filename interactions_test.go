package act_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/webermarci/act"
)

func TestRespondPreservesSchemaNumberPrecision(t *testing.T) {
	run := runFixture(t, "cancellation")
	dir := filepath.Join(run.StepInteractionsDir("slow"), "number")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const request = `{"title":"Enter the exact number","schema":{"const":9007199254740993}}`
	if err := os.WriteFile(filepath.Join(dir, "request.json"), []byte(request), 0600); err != nil {
		t.Fatal(err)
	}

	_, done := startRun(t, run)
	waitForRun(t, done, "step to start", func() (bool, error) {
		state, err := run.StepState("slow")
		return state.Status == act.StatusRunning, err
	})

	err := run.Respond("slow", "number", json.Number("9007199254740992"))
	requireErrorIs(t, err, act.ErrSchemaValidation)

	const want = "9007199254740993"
	if err := run.Respond("slow", "number", json.Number(want)); err != nil {
		t.Fatal(err)
	}
	answer, err := run.ReadResponse("slow", "number")
	if err != nil {
		t.Fatal(err)
	}
	if string(answer) != want {
		t.Fatalf("ReadResponse: got %s, want %s", answer, want)
	}
}
