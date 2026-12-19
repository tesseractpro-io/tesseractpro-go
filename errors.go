package tesseractpro

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxErrorBody bounds how much of an error response is read.
const maxErrorBody = 1 << 20

// APIError is the common part of every API error: a non-2xx response, usually
// an RFC 9457 problem. Each typed error embeds it, so errors.As with
// *APIError matches every API error, and with a typed error only its family.
type APIError struct {
	// Status is the HTTP status code.
	Status int
	// Code is the problem's stable code; empty when the body was not a
	// problem document.
	Code ProblemCode
	// RequestID identifies the request for support.
	RequestID string
	// Problem is the decoded problem; nil when the body was not one.
	Problem *Problem
	// Header holds the response headers.
	Header http.Header
	// Body is the raw response body (at most 1 MiB).
	Body []byte
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "tesseractpro: %d", e.Status)
	if e.Code != "" {
		fmt.Fprintf(&b, " %s", e.Code)
	}
	if e.Problem != nil {
		msg := e.Problem.Detail
		if msg == "" {
			msg = e.Problem.Title
		}
		if msg != "" {
			fmt.Fprintf(&b, ": %s", msg)
		}
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " (request %s)", e.RequestID)
	}
	return b.String()
}

// BadRequestError is a malformed request: unparseable JSON, a bad query
// parameter, an unknown or expired cursor (code invalid-request), or a
// trading write without an Idempotency-Key (code idempotency-key-required);
// 400.
type BadRequestError struct{ *APIError }

// AuthenticationError means the key did not authenticate: missing,
// unknown, revoked or expired (codes unauthenticated, invalid-api-key,
// api-key-expired; 401).
type AuthenticationError struct{ *APIError }

// PlanRequiredError means the account is not on the Pro plan (code
// plan-required, 402).
type PlanRequiredError struct{ *APIError }

// PermissionError means the key may not do this (codes insufficient-scope,
// api-key-blocked, api-access-suspended, account-blocked; 403; and
// *TradingSuspendedError and *TradingAccountDisabledError).
type PermissionError struct {
	*APIError
	// Scope is the scope the operation needs, with insufficient-scope.
	Scope Scope
}

// NotFoundError means no such resource is visible to the key (codes
// not-found, trades-not-recorded; 404).
type NotFoundError struct{ *APIError }

// ConflictError means the first request with the same Idempotency-Key is
// still running (code idempotency-in-progress, 409).
type ConflictError struct{ *APIError }

// PreconditionFailedError means If-Match named a version that is no longer
// current (code precondition-failed, 412).
type PreconditionFailedError struct {
	*APIError
	// CurrentETag is the resource's current ETag.
	CurrentETag string
}

// ValidationError means the request was well-formed but invalid (codes
// validation-failed, unsupported-timeframe, idempotency-key-reused; 422).
type ValidationError struct {
	*APIError
	// Errors lists each invalid field, with validation-failed.
	Errors []FieldError
}

// OrderRejectedError means an order, or a change to it, was refused (code
// order-rejected, 422). Reason says why. It is a *ValidationError too.
type OrderRejectedError struct {
	*ValidationError
	// Reason says why the order was refused; reasons added within v1
	// arrive as they are; empty when the response did not say.
	Reason OrderRejectReason
}

// TradingSuspendedError means trading is suspended for this key: it makes
// no trading writes; its reads keep working (code trading-suspended, 403).
// It is a *PermissionError too.
type TradingSuspendedError struct{ *PermissionError }

// TradingAccountDisabledError means orders on this paper account cannot be
// placed, moved or closed; they can be cancelled (code
// trading-account-disabled, 403). It is a *PermissionError too.
type TradingAccountDisabledError struct{ *PermissionError }

// TradingDisabledError means trading is switched off for maintenance (code
// trading-disabled, 503). It is returned once the client's retries are used
// up, and is a *ServerError too.
type TradingDisabledError struct{ *ServerError }

// RateLimitError means a rate limit was reached (code rate-limited, 429).
type RateLimitError struct {
	*APIError
	// RetryAfter is how long to wait before retrying; zero when the
	// response did not say.
	RetryAfter time.Duration
}

// ServerError is an unexpected server error or an unavailable dependency
// (codes internal, unavailable; 5xx).
type ServerError struct {
	*APIError
	// RetryAfter is how long to wait before retrying, when the response
	// said so.
	RetryAfter time.Duration
}

func (e *BadRequestError) Unwrap() error         { return e.APIError }
func (e *AuthenticationError) Unwrap() error     { return e.APIError }
func (e *PlanRequiredError) Unwrap() error       { return e.APIError }
func (e *PermissionError) Unwrap() error         { return e.APIError }
func (e *NotFoundError) Unwrap() error           { return e.APIError }
func (e *ConflictError) Unwrap() error           { return e.APIError }
func (e *PreconditionFailedError) Unwrap() error { return e.APIError }
func (e *ValidationError) Unwrap() error         { return e.APIError }
func (e *OrderRejectedError) Unwrap() error      { return e.ValidationError }
func (e *TradingSuspendedError) Unwrap() error   { return e.PermissionError }
func (e *TradingAccountDisabledError) Unwrap() error {
	return e.PermissionError
}
func (e *TradingDisabledError) Unwrap() error { return e.ServerError }
func (e *RateLimitError) Unwrap() error       { return e.APIError }
func (e *ServerError) Unwrap() error          { return e.APIError }

// errorFromResponse reads a non-2xx response into its typed error.
func errorFromResponse(resp *http.Response) error {
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	base := &APIError{
		Status:    resp.StatusCode,
		RequestID: resp.Header.Get("Request-Id"),
		Header:    resp.Header,
		Body:      body,
	}
	var p Problem
	if json.Unmarshal(body, &p) == nil && p.Code != "" {
		base.Problem = &p
		base.Code = p.Code
		if base.RequestID == "" {
			base.RequestID = p.RequestID
		}
	}
	return classify(base)
}

func classify(e *APIError) error {
	retryAfter, _ := parseRetryAfter(e.Header, time.Now())
	switch e.Code {
	case CodeInvalidRequest, CodeIdempotencyKeyRequired:
		return &BadRequestError{APIError: e}
	case CodeUnauthenticated, CodeInvalidAPIKey, CodeAPIKeyExpired:
		return &AuthenticationError{APIError: e}
	case CodePlanRequired:
		return &PlanRequiredError{APIError: e}
	case CodeInsufficientScope, CodeAPIKeyBlocked, CodeAPIAccessSuspended, CodeAccountBlocked:
		return permissionError(e)
	case CodeTradingSuspended:
		return &TradingSuspendedError{permissionError(e)}
	case CodeTradingAccountDisabled:
		return &TradingAccountDisabledError{permissionError(e)}
	case CodeNotFound, CodeTradesNotRecorded:
		return &NotFoundError{APIError: e}
	case CodeIdempotencyInProgress:
		return &ConflictError{APIError: e}
	case CodePreconditionFailed:
		return &PreconditionFailedError{APIError: e, CurrentETag: e.Header.Get("ETag")}
	case CodeValidationFailed, CodeUnsupportedTimeframe, CodeIdempotencyKeyReused:
		return validationError(e)
	case CodeOrderRejected:
		oe := &OrderRejectedError{ValidationError: validationError(e)}
		if e.Problem != nil && e.Problem.Reason != nil {
			oe.Reason = *e.Problem.Reason
		}
		return oe
	case CodeRateLimited:
		return &RateLimitError{APIError: e, RetryAfter: retryAfter}
	case CodeInternal, CodeUnavailable:
		return &ServerError{APIError: e, RetryAfter: retryAfter}
	case CodeTradingDisabled:
		return &TradingDisabledError{&ServerError{APIError: e, RetryAfter: retryAfter}}
	}
	// Unknown or missing code: classify by status.
	switch s := e.Status; {
	case s == http.StatusBadRequest:
		return &BadRequestError{APIError: e}
	case s == http.StatusUnauthorized:
		return &AuthenticationError{APIError: e}
	case s == http.StatusPaymentRequired:
		return &PlanRequiredError{APIError: e}
	case s == http.StatusForbidden:
		return permissionError(e)
	case s == http.StatusNotFound:
		return &NotFoundError{APIError: e}
	case s == http.StatusConflict:
		return &ConflictError{APIError: e}
	case s == http.StatusPreconditionFailed:
		return &PreconditionFailedError{APIError: e, CurrentETag: e.Header.Get("ETag")}
	case s == http.StatusUnprocessableEntity:
		return validationError(e)
	case s == http.StatusTooManyRequests:
		return &RateLimitError{APIError: e, RetryAfter: retryAfter}
	case s >= 500:
		return &ServerError{APIError: e, RetryAfter: retryAfter}
	}
	return e
}

func permissionError(e *APIError) *PermissionError {
	pe := &PermissionError{APIError: e}
	if e.Problem != nil && e.Problem.Scope != nil {
		pe.Scope = *e.Problem.Scope
	}
	return pe
}

func validationError(e *APIError) *ValidationError {
	ve := &ValidationError{APIError: e}
	if e.Problem != nil {
		ve.Errors = e.Problem.Errors
	}
	return ve
}
