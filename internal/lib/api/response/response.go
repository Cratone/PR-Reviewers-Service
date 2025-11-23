package response

import (
	"fmt"
	"strings"

	"github.com/go-playground/validator/v10"
)

type Response struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

const (
	StatusOK    = "OK"
	StatusError = "Error"
)

func OK() Response {
	return Response{Status: StatusOK}
}

func Error(msg string) Response {
	return Response{Status: StatusError, Error: msg}
}

func ValidationError(errs validator.ValidationErrors) Response {
	messages := make([]string, 0, len(errs))

	for _, err := range errs {
		switch err.ActualTag() {
		case "required":
			messages = append(messages, fmt.Sprintf("field %s is required", err.Field()))
		case "url":
			messages = append(messages, fmt.Sprintf("field %s is not a valid URL", err.Field()))
		default:
			messages = append(messages, fmt.Sprintf("field %s is invalid", err.Field()))
		}
	}

	return Response{Status: StatusError, Error: strings.Join(messages, ", ")}
}
