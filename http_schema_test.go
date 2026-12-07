package act_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/webermarci/act"
)

type schemaDetail struct {
	Path    string `json:"path"`
	Keyword string `json:"keyword"`
	Message string `json:"message"`
}

func requireSchemaErrorDetails(t *testing.T, body []byte, want ...schemaDetail) {
	t.Helper()

	var got struct {
		Error   string         `json:"error"`
		Details []schemaDetail `json:"details"`
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Error != act.ErrSchemaValidation.Error() || len(got.Details) != len(want) {
		t.Fatalf("schema error: got %+v, want %q with %+v", got, act.ErrSchemaValidation, want)
	}

	details := make(map[schemaDetail]int, len(want))
	for _, detail := range got.Details {
		details[detail]++
	}
	for _, detail := range want {
		if details[detail] == 0 {
			t.Errorf("missing schema detail %+v in %+v", detail, got.Details)
		}
		details[detail]--
	}
}
