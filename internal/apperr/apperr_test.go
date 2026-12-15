package apperr

import (
	"context"
	"errors"
	"testing"
)

func TestErrorFormattingAndUnwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("root cause")

	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "message only",
			err:  New(CategoryValidation, "invalid flag"),
			want: "validation: invalid flag",
		},
		{
			name: "wrapped with message",
			err:  Wrap(CategoryConfig, "parse timeout", cause),
			want: "config: parse timeout: root cause",
		},
		{
			name: "wrapped without message",
			err:  Wrap(CategoryExternalAPI, "", cause),
			want: "external_api: root cause",
		},
		{
			name: "category only",
			err:  New(CategoryInternal, ""),
			want: "internal",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}

	wrapped := Wrap(CategoryConfig, "load", cause)
	if !errors.Is(wrapped, cause) {
		t.Fatalf("expected errors.Is(wrapped, cause) to be true")
	}
}

func TestCategoryOfAndUserMessageOf(t *testing.T) {
	t.Parallel()

	if got := CategoryOf(nil); got != "" {
		t.Fatalf("CategoryOf(nil) = %q, want empty", got)
	}
	if got := UserMessageOf(nil); got != "" {
		t.Fatalf("UserMessageOf(nil) = %q, want empty", got)
	}

	userErr := NewUser(CategoryPermission, "You do not have permission.")
	if !IsCategory(userErr, CategoryPermission) {
		t.Fatalf("expected permission category")
	}
	if got := UserMessageOf(userErr); got != "You do not have permission." {
		t.Fatalf("UserMessageOf(userErr) = %q", got)
	}

	attached := Wrap(CategoryUser, "internal detail", errors.New("secret")).WithUserMessage("Safe message")
	if got := UserMessageOf(attached); got != "Safe message" {
		t.Fatalf("UserMessageOf(attached) = %q", got)
	}

	if got := CategoryOf(context.DeadlineExceeded); got != CategoryTimeout {
		t.Fatalf("CategoryOf(DeadlineExceeded) = %q, want %q", got, CategoryTimeout)
	}
	if got := UserMessageOf(context.DeadlineExceeded); got != "The operation timed out. Please try again." {
		t.Fatalf("unexpected timeout user message: %q", got)
	}

	if got := CategoryOf(context.Canceled); got != CategoryCanceled {
		t.Fatalf("CategoryOf(Canceled) = %q, want %q", got, CategoryCanceled)
	}
	if got := UserMessageOf(context.Canceled); got != "The operation was canceled." {
		t.Fatalf("unexpected canceled user message: %q", got)
	}

	plain := errors.New("sensitive stack trace")
	if got := CategoryOf(plain); got != CategoryInternal {
		t.Fatalf("CategoryOf(plain) = %q, want %q", got, CategoryInternal)
	}
	if got := UserMessageOf(plain); got != DefaultUserMessage {
		t.Fatalf("UserMessageOf(plain) = %q, want %q", got, DefaultUserMessage)
	}
}
