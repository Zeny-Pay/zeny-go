package zeny

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	apiPrefix          = "/api/merchant/v1"
	baseDelay          = 500 * time.Millisecond
	maxDelay           = 8 * time.Second
	maxRetryAfter      = 60 * time.Second
	inProgressCode     = "idempotency_key_in_progress"
	maxResponseBytes   = 8 << 20
	unknownOutcomeText = "Could not reach the Zeny API; the outcome is unknown. Retry with the same idempotency key (Error.IdempotencyKey) or read the object."
)

// Response describes the HTTP answer an object came from.
type Response struct {
	StatusCode int
	// RequestID identifies the request to Zeny support.
	RequestID string
	// IdempotentReplayed is true when the API answered a POST from its stored
	// result for this key instead of acting again.
	IdempotentReplayed bool
	// IdempotencyKey is the key a POST carried, generated when none was given.
	IdempotencyKey string
	Header         http.Header
}

// RequestOptions are per-call settings for a POST.
type RequestOptions struct {
	// IdempotencyKey makes the POST safe to repeat: the same key and body
	// return the first result and nothing is done twice. 1 to 255 printable
	// ASCII characters. The SDK generates one when empty, and every retry
	// of the call reuses it.
	IdempotencyKey string
}

var idempotencyKeyPattern = regexp.MustCompile(`^[\x20-\x7E]{1,255}$`)

type transport struct {
	apiKey     string
	baseURL    string
	maxRetries int
	timeout    time.Duration
	http       *http.Client
	userAgent  string

	// Injected for tests.
	sleep  func(context.Context, time.Duration) error
	jitter func() float64
	now    func() time.Time
}

func newTransport(apiKey string, cfg config) *transport {
	h := *cfg.httpClient // a copy, so the caller's client is not changed
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &transport{
		apiKey:     apiKey,
		baseURL:    cfg.baseURL,
		maxRetries: cfg.maxRetries,
		timeout:    cfg.timeout,
		http:       &h,
		userAgent:  "zeny-go/" + Version,
		sleep:      sleepCtx,
		jitter:     mrand.Float64,
		now:        time.Now,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("zeny: could not generate an idempotency key")
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

type request struct {
	method string
	path   string
	query  url.Values
	body   any // POST only; nil sends {}
	opts   *RequestOptions
}

// do runs one call with retries and decodes a 2xx JSON object into out.
func (t *transport) do(ctx context.Context, r request, out any) (*Response, error) {
	if ctx == nil {
		return nil, errors.New("zeny: nil context")
	}
	key := ""
	var body []byte
	if r.method == http.MethodPost {
		var err error
		if key, err = newUUID(); err != nil {
			return nil, err
		}
		if r.opts != nil && r.opts.IdempotencyKey != "" {
			if !idempotencyKeyPattern.MatchString(r.opts.IdempotencyKey) {
				return nil, errors.New("zeny: idempotency key must be 1-255 printable ASCII characters")
			}
			key = r.opts.IdempotencyKey
		}
		if r.body == nil {
			body = []byte("{}")
		} else if body, err = json.Marshal(r.body); err != nil {
			return nil, fmt.Errorf("zeny: encode request: %w", err)
		}
	}
	for attempt := 0; ; attempt++ {
		resp, retryable, err := t.send(ctx, r, key, body, out)
		if err == nil {
			return resp, nil
		}
		if attempt >= t.maxRetries || !retryable || ctx.Err() != nil {
			return nil, err
		}
		var ze *Error
		errors.As(err, &ze)
		if serr := t.sleep(ctx, t.delay(attempt, ze)); serr != nil {
			return nil, err // the last API error says more than "context canceled"
		}
	}
}

// delay is the server's Retry-After when it sent one, else full-jitter backoff.
func (t *transport) delay(attempt int, err *Error) time.Duration {
	if err != nil && err.retryAfterSet {
		return err.RetryAfter
	}
	window := math.Min(float64(maxDelay), float64(baseDelay)*math.Pow(2, float64(attempt)))
	return time.Duration(t.jitter() * window)
}

// send makes one attempt. It reports whether a failure may be retried.
func (t *transport) send(ctx context.Context, r request, key string, body []byte, out any) (*Response, bool, error) {
	u := t.baseURL + apiPrefix + r.path
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	actx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(actx, r.method, u, rd)
	if err != nil {
		return nil, false, fmt.Errorf("zeny: build request for %s", r.path) // never quote the URL error: no secrets, but keep it terse
	}
	req.Header.Set("Authorization", "Bearer "+t.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", t.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	res, err := t.http.Do(req)
	if err != nil {
		return nil, true, connectionError(actx, err, key)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, true, connectionError(actx, err, key)
	}

	meta := &Response{
		StatusCode:         res.StatusCode,
		RequestID:          res.Header.Get("X-Request-ID"),
		IdempotentReplayed: res.Header.Get("Idempotent-Replayed") == "true",
		IdempotencyKey:     key,
		Header:             res.Header,
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if !isJSONObject(raw) {
			return nil, false, &Error{Type: "api_error", Code: "unexpected_response", Message: "The Zeny API returned a response that was not a JSON object.",
				RequestID: meta.RequestID, StatusCode: res.StatusCode, IdempotencyKey: key}
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, false, &Error{Type: "api_error", Code: "unexpected_response", Message: "Could not decode the Zeny API response: " + err.Error(),
				RequestID: meta.RequestID, StatusCode: res.StatusCode, IdempotencyKey: key,
				// The API accepted it: a POST may have moved money, so read the
				// object or retry with the same key, never a fresh one.
				outcomeUnknown: key != ""}
		}
		return meta, false, nil
	}
	ze := apiError(res.StatusCode, raw, meta.RequestID, key)
	if ra, ok := parseRetryAfter(res.Header.Get("Retry-After"), t.now()); ok {
		ze.RetryAfter, ze.retryAfterSet = ra, true
	}
	retryable := res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests || ze.Code == inProgressCode
	return nil, retryable, ze
}

func isJSONObject(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{' && json.Valid(raw)
}

// connectionError never carries the cause's text: a transport error can quote the URL.
func connectionError(ctx context.Context, cause error, key string) *Error {
	e := &Error{Type: typeConnection, Code: "network_error", Message: unknownOutcomeText, IdempotencyKey: key}
	switch {
	case errors.Is(cause, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		e.Code, e.cause = "canceled", context.Canceled
	case errors.Is(cause, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		e.Code, e.cause = "timeout", context.DeadlineExceeded
	}
	return e
}

// apiError maps the documented error body; anything else is an api_error.
func apiError(status int, raw []byte, requestID, key string) *Error {
	var body struct {
		Error *struct {
			Type      *string       `json:"type"`
			Code      *string       `json:"code"`
			Message   *string       `json:"message"`
			Param     *string       `json:"param"`
			Details   []ErrorDetail `json:"details"`
			RequestID *string       `json:"requestId"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Error == nil {
		return &Error{Type: "api_error", Code: "unexpected_response", Message: fmt.Sprintf("Unexpected response from the Zeny API (HTTP %d)", status),
			RequestID: requestID, StatusCode: status, IdempotencyKey: key}
	}
	e := body.Error
	out := &Error{Type: "api_error", Code: "unknown", Message: fmt.Sprintf("Zeny API error (HTTP %d)", status),
		RequestID: requestID, StatusCode: status, IdempotencyKey: key, Details: e.Details}
	if e.Type != nil {
		out.Type = *e.Type
	}
	if e.Code != nil {
		out.Code = *e.Code
	}
	if e.Message != nil {
		out.Message = *e.Message
	}
	if e.Param != nil {
		out.Param = *e.Param
	}
	if e.RequestID != nil {
		out.RequestID = *e.RequestID
	}
	return out
}

// parseRetryAfter reads delta-seconds or an HTTP-date, capped at 60 s.
func parseRetryAfter(h string, now time.Time) (time.Duration, bool) {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0, false
	}
	if n, err := strconv.ParseUint(h, 10, 64); err == nil {
		return min(time.Duration(min(n, 3600))*time.Second, maxRetryAfter), true
	} else if errors.Is(err, strconv.ErrRange) {
		return maxRetryAfter, true
	}
	at, err := http.ParseTime(h)
	if err != nil {
		return 0, false
	}
	d := at.Sub(now)
	if d < 0 {
		d = 0
	}
	if rem := d % time.Second; rem != 0 {
		d += time.Second - rem // round up: never retry before the server asked
	}
	return min(d, maxRetryAfter), true
}
