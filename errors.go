package zeny

import (
	"errors"
	"fmt"
	"time"
)

// ErrorDetail is one field-level problem the API reported.
type ErrorDetail struct {
	Param   string `json:"param"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// ID is the public id of an existing object the item points at, for
	// example the link that already has a reference (409 duplicate_reference).
	ID string `json:"id"`
}

// Error is every error the SDK returns from an API call, and from ConstructEvent.
//
// Match its kind with errors.Is against the sentinels below:
//
//	if errors.Is(err, zeny.ErrNotFound) { ... }
//
// or read it with errors.As to get the code, request id and idempotency key.
type Error struct {
	// Type is the error family: invalid_request, authentication, permission,
	// not_found, conflict, idempotency_error, rate_limit, provider_unavailable,
	// overloaded, api_error, connection_error or signature_verification.
	Type string
	// Code is the specific reason, for example "payment_link_has_payments".
	Code    string
	Message string
	// Param names the request field at fault, when there is one.
	Param   string
	Details []ErrorDetail
	// RequestID identifies the request to Zeny support.
	RequestID string
	// StatusCode is the HTTP status, or 0 when no response arrived.
	StatusCode int
	// IdempotencyKey is the key the failed POST carried, or "" for a GET.
	// To retry a failed or unknown-outcome POST, pass this same key again:
	// a fresh key could move money twice.
	IdempotencyKey string
	// RetryAfter is the server's Retry-After, capped at 60 s, or 0 when not sent.
	RetryAfter time.Duration

	retryAfterSet  bool
	outcomeUnknown bool
	cause          error // only context.Canceled or context.DeadlineExceeded // a Retry-After of 0 is still an answer
}

func (e *Error) Error() string {
	s := "zeny: " + e.Type
	if e.Code != "" && e.Code != e.Type {
		s += " (" + e.Code + ")"
	}
	if e.StatusCode != 0 {
		s += fmt.Sprintf(" HTTP %d", e.StatusCode)
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	if e.RequestID != "" {
		s += " [request " + e.RequestID + "]"
	}
	return s
}

// Is reports whether target is a sentinel of the same Type, so errors.Is(err,
// zeny.ErrRateLimit) matches any rate-limit error.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == "" && t.Type == e.Type
}

// OutcomeUnknown reports whether the request may have been acted on although
// no answer arrived (a network error or timeout). Retry it with the same
// IdempotencyKey, or read the object, before trying anything new.
func (e *Error) OutcomeUnknown() bool { return e.outcomeUnknown || e.Type == typeConnection }

// Unwrap exposes the caller's own cancellation or deadline, so
// errors.Is(err, context.Canceled) works.
func (e *Error) Unwrap() error { return e.cause }

const typeConnection = "connection_error"

// Sentinels for errors.Is. Each matches every Error of its Type.
var (
	ErrInvalidRequest        = &Error{Type: "invalid_request"}
	ErrAuthentication        = &Error{Type: "authentication"}
	ErrPermission            = &Error{Type: "permission"}
	ErrNotFound              = &Error{Type: "not_found"}
	ErrConflict              = &Error{Type: "conflict"}
	ErrIdempotency           = &Error{Type: "idempotency_error"}
	ErrRateLimit             = &Error{Type: "rate_limit"}
	ErrProviderUnavailable   = &Error{Type: "provider_unavailable"}
	ErrOverloaded            = &Error{Type: "overloaded"}
	ErrAPI                   = &Error{Type: "api_error"}
	ErrConnection            = &Error{Type: typeConnection}
	ErrSignatureVerification = &Error{Type: "signature_verification"}
)

// AsError returns err as a *Error when it is one.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
