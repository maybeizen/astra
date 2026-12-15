// Package apperr defines typed application error categories and user-safe error wrappers.
package apperr

import (
	"context"
	"errors"
	"fmt"
)

// Category classifies application errors for logging, metrics, and user-facing messaging.
type Category string

const (
	// CategoryConfig indicates a configuration loading or validation error.
	CategoryConfig Category = "config"
	// CategoryRegistration indicates a command, event, middleware, or module registration error.
	CategoryRegistration Category = "registration"
	// CategoryValidation indicates invalid input or schema validation failure.
	CategoryValidation Category = "validation"
	// CategoryPermission indicates missing user or bot permissions or authorization rejection.
	CategoryPermission Category = "permission"
	// CategoryUser indicates an expected user-facing command rejection.
	CategoryUser Category = "user"
	// CategoryInternal indicates an unexpected internal failure.
	CategoryInternal Category = "internal"
	// CategoryExternalAPI indicates a Discord or other external API failure.
	CategoryExternalAPI Category = "external_api"
	// CategoryTimeout indicates an operation exceeded its deadline.
	CategoryTimeout Category = "timeout"
	// CategoryCanceled indicates an operation was canceled via context.
	CategoryCanceled Category = "canceled"
)

// DefaultUserMessage is returned to Discord users when an internal error occurs.
const DefaultUserMessage = "An unexpected internal error occurred while processing your request."

// Error is a structured application error with a category, optional safe user message, and wrapped cause.
type Error struct {
	Category    Category
	Message     string
	UserMessage string
	Cause       error
}

// New creates a new categorized Error without an underlying cause.
func New(category Category, message string) *Error {
	return &Error{
		Category: category,
		Message:  message,
	}
}

// Wrap wraps an existing error with a category and contextual message.
func Wrap(category Category, message string, cause error) *Error {
	return &Error{
		Category: category,
		Message:  message,
		Cause:    cause,
	}
}

// NewUser creates a user-facing error whose message is safe to display to Discord users.
func NewUser(category Category, userMessage string) *Error {
	return &Error{
		Category:    category,
		Message:     userMessage,
		UserMessage: userMessage,
	}
}

// WithUserMessage attaches a safe user-facing message to the error and returns it.
func (e *Error) WithUserMessage(msg string) *Error {
	e.UserMessage = msg
	return e
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Cause != nil {
		if e.Message != "" {
			return fmt.Sprintf("%s: %s: %v", e.Category, e.Message, e.Cause)
		}
		return fmt.Sprintf("%s: %v", e.Category, e.Cause)
	}
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Category, e.Message)
	}
	return string(e.Category)
}

// Unwrap returns the underlying cause for errors.Is and errors.As.
func (e *Error) Unwrap() error {
	return e.Cause
}

// CategoryOf returns the Category of err, inspecting context errors and wrapped *Error values.
func CategoryOf(err error) Category {
	if err == nil {
		return ""
	}
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr.Category
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return CategoryTimeout
	}
	if errors.Is(err, context.Canceled) {
		return CategoryCanceled
	}
	return CategoryInternal
}

// IsCategory reports whether err belongs to the given Category.
func IsCategory(err error, category Category) bool {
	return CategoryOf(err) == category
}

// UserMessageOf returns a safe user-facing message for err.
// Internal error details are never exposed.
func UserMessageOf(err error) string {
	if err == nil {
		return ""
	}
	var appErr *Error
	if errors.As(err, &appErr) && appErr.UserMessage != "" {
		return appErr.UserMessage
	}
	switch CategoryOf(err) {
	case CategoryTimeout:
		return "The operation timed out. Please try again."
	case CategoryCanceled:
		return "The operation was canceled."
	default:
		return DefaultUserMessage
	}
}
