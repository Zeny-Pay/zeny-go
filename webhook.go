package zeny

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	signatureHeader  = "Webhook-Signature"
	timestampHeader  = "Webhook-Timestamp"
	signaturePrefix  = "sha256="
	defaultTolerance = 5 * time.Minute
)

// WebhookOptions changes ConstructEventWithOptions.
type WebhookOptions struct {
	// Tolerance is the largest gap allowed between now and Webhook-Timestamp,
	// either way. Default 5 minutes.
	Tolerance time.Duration
	// Now is the clock; for tests. Default time.Now.
	Now func() time.Time
}

// ConstructEvent verifies a Zeny webhook and returns its event.
//
// payload must be the raw request body, byte for byte, never re-encoded JSON.
// The signature is HMAC-SHA256 over "<Webhook-Timestamp>.<body>" keyed with
// the whole webhook secret (whsec_…), and the timestamp must be within 5
// minutes. A failure is an *Error matching ErrSignatureVerification, with
// Code signature_missing, signature_malformed, signature_mismatch,
// timestamp_out_of_tolerance, invalid_payload, secret_missing or
// tolerance_invalid.
//
// Verifying does not stop a replay inside the window: store each event ID
// under a unique constraint and skip one you have seen. An unknown Type
// passes through; skip types you do not handle.
//
//	func handler(w http.ResponseWriter, r *http.Request) {
//		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
//		event, err := zeny.ConstructEvent(body, r.Header, os.Getenv("ZENY_WEBHOOK_SECRET"))
//		if err != nil {
//			http.Error(w, "bad signature", http.StatusBadRequest)
//			return
//		}
//		...
//	}
func ConstructEvent(payload []byte, header http.Header, secret string) (*Event, error) {
	return ConstructEventWithOptions(payload, header, secret, WebhookOptions{})
}

// ConstructEventWithOptions is ConstructEvent with a custom tolerance or clock.
func ConstructEventWithOptions(payload []byte, header http.Header, secret string, opts WebhookOptions) (*Event, error) {
	if secret == "" {
		return nil, &Error{Type: "signature_verification", Code: "secret_missing", Message: "The webhook secret (whsec_...) is empty."}
	}
	if opts.Tolerance < 0 {
		return nil, &Error{Type: "signature_verification", Code: "tolerance_invalid", Message: "The webhook tolerance must not be negative."}
	}
	tolerance := opts.Tolerance
	if tolerance == 0 {
		tolerance = defaultTolerance
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	ts := header.Get(timestampHeader)
	sigHeader := header.Get(signatureHeader)
	if ts == "" || sigHeader == "" {
		return nil, sigErr("signature_missing", "The Webhook-Timestamp or Webhook-Signature header is missing or empty.")
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || strings.TrimLeft(ts, "0123456789") != "" {
		return nil, sigErr("timestamp_out_of_tolerance", "The webhook timestamp is not a Unix time in seconds.")
	}
	age := math.Abs(float64(now().Unix() - sec))
	if age > tolerance.Seconds() {
		return nil, sigErr("timestamp_out_of_tolerance", "The webhook timestamp is outside the tolerance window.")
	}
	hexSig, ok := strings.CutPrefix(sigHeader, signaturePrefix)
	got, derr := hex.DecodeString(hexSig)
	if !ok || derr != nil || len(got) != sha256.Size {
		return nil, sigErr("signature_malformed", "The webhook signature must be sha256= and 64 hex characters.")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)
	if !hmac.Equal(mac.Sum(nil), got) {
		return nil, sigErr("signature_mismatch", "The webhook signature does not match.")
	}

	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, sigErr("invalid_payload", "The webhook body is not a JSON object.")
	}
	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, sigErr("invalid_payload", "The webhook body is not a valid event: "+err.Error())
	}
	return &event, nil
}

func sigErr(code, msg string) *Error {
	return &Error{Type: "signature_verification", Code: code, Message: msg}
}
