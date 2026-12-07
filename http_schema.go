package act

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

type schemaErrorDetail struct {
	Path    string `json:"path"`
	Keyword string `json:"keyword"`
	Message string `json:"message"`
}

var jsonPointerToken = strings.NewReplacer("~", "~0", "/", "~1")

func httpSchemaValidationError(w http.ResponseWriter, err error) {
	response := struct {
		Error   string              `json:"error"`
		Details []schemaErrorDetail `json:"details"`
	}{
		Error:   ErrSchemaValidation.Error(),
		Details: []schemaErrorDetail{},
	}

	var validation *jsonschema.ValidationError
	if errors.As(err, &validation) {
		response.Details = appendSchemaErrorDetails(response.Details, validation)
	}

	httpJSON(w, http.StatusUnprocessableEntity, response)
}

func appendSchemaErrorDetails(details []schemaErrorDetail, validation *jsonschema.ValidationError) []schemaErrorDetail {
	if len(validation.Causes) != 0 {
		for _, cause := range validation.Causes {
			details = appendSchemaErrorDetails(details, cause)
		}
		return details
	}

	// BasicOutput formats the instance pointer without exposing the schema location.
	output := validation.BasicOutput()
	detail := schemaErrorDetail{Path: output.InstanceLocation, Keyword: "schema"}

	keyword := validation.ErrorKind.KeywordPath()
	if len(keyword) != 0 {
		detail.Keyword = keyword[0]
	}

	switch failure := validation.ErrorKind.(type) {
	case *kind.Required:
		for _, name := range failure.Missing {
			details = append(details, schemaErrorDetail{
				Path:    detail.Path + "/" + jsonPointerToken.Replace(name),
				Keyword: detail.Keyword,
				Message: "This field is required.",
			})
		}
		return details

	case *kind.MinLength:
		detail.Message = fmt.Sprintf("Must contain at least %d characters.", failure.Want)
		if failure.Want == 1 {
			detail.Message = "Must not be empty."
		}

	case *kind.Minimum:
		places, exact := failure.Want.FloatPrec()
		if exact {
			detail.Message = fmt.Sprintf("Must be greater than or equal to %s.", failure.Want.FloatString(places))
		} else {
			detail.Message = output.Error.String()
		}

	case *kind.Format:
		detail.Message = fmt.Sprintf("Must match the %q format.", failure.Want)

	case *kind.ContentEncoding:
		detail.Message = fmt.Sprintf("Must be encoded as %q.", failure.Want)

	case *kind.ContentMediaType:
		detail.Message = fmt.Sprintf("Must match the %q media type.", failure.Want)

	case *kind.Not:
		detail.Keyword = "not"
		detail.Message = "Must not match the excluded schema."

	case *kind.Schema, *kind.Group, *kind.Reference, *kind.RefCycle, *kind.InvalidJsonValue, *kind.FalseSchema:
		detail.Message = "Value does not match the schema."

	default:
		detail.Message = output.Error.String()
	}

	return append(details, detail)
}
