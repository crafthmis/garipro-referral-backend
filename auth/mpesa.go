package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ─── Gateway configuration ────────────────────────────────────────────────────

const (
	defaultMpesaGatewayURL     = "https://mpesa.chajagrid.com/stkpush/process"
	defaultMpesaGatewayTimeout = 90 // seconds; the call waits for the customer to pay
)

// mpesaGatewayURL returns the gateway address from MPESA_GATEWAY_URL, adding
// https:// when the configured value has no scheme.
func mpesaGatewayURL() string {
	raw := strings.TrimSpace(os.Getenv("MPESA_GATEWAY_URL"))
	if raw == "" {
		return defaultMpesaGatewayURL
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	return raw
}

// realGatewayHost is the live gateway. Outside production a request to it is refused unless
// MPESA_ALLOW_REAL_GATEWAY=true, so a development or test run can never send a real prompt to a customer.
const realGatewayHost = "mpesa.chajagrid.com"

// realGatewayBlocked reports whether a request to gatewayURL must be refused: not production, the host
// is the live gateway and MPESA_ALLOW_REAL_GATEWAY is not "true".
func realGatewayBlocked(gatewayURL string) bool {
	if os.Getenv("GO_ENV") == "production" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("MPESA_ALLOW_REAL_GATEWAY")), "true") {
		return false
	}
	u, err := neturl.Parse(gatewayURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), realGatewayHost)
}

func mpesaGatewayTimeout() time.Duration {
	secs, err := strconv.Atoi(os.Getenv("MPESA_GATEWAY_TIMEOUT_SECONDS"))
	if err != nil || secs <= 0 {
		secs = defaultMpesaGatewayTimeout
	}
	return time.Duration(secs) * time.Second
}

// ─── Gateway result types ─────────────────────────────────────────────────────

// Outcomes of a gateway payment call.
const (
	GatewayOutcomePaid      = "paid"      // top-level status "00" AND a receipt
	GatewayOutcomeCancelled = "cancelled" // customer cancelled on the handset (1032)
	GatewayOutcomeFailed    = "failed"    // the gateway reported a failure
	GatewayOutcomePending   = "pending"   // reply could not be trusted either way
)

// GatewayPaymentResult is the interpreted reply of the payment gateway.
type GatewayPaymentResult struct {
	Outcome           string
	Message           string  // the gateway's own message, shown to the customer
	CheckoutRequestID string  // top level checkoutRequestId
	MerchantRequestID string  // top level, or inside merchantMsg
	Receipt           string  // mpesaMetaData MpesaReceiptNumber
	Amount            float64 // mpesaMetaData Amount; HasAmount says whether it was sent
	HasAmount         bool
	Code              string // the raw status / Status value, for logs
	HTTPStatus        int
	Raw               []byte // reply body, kept for audit
}

// GatewayError is returned when no usable reply was obtained.
//
// NotSent is true only when the request provably never left this server: the
// connection to the gateway could not be established (dial or DNS failure) or the
// request could not be built. Every other failure (timeout, connection reset,
// EOF, a reply that could not be read) means the request MAY have reached the
// customer, so the payment must stay pending and the customer must not be told
// that nothing was charged. Timeout marks the failures that were a timeout or a
// broken reply.
type GatewayError struct {
	Timeout bool
	NotSent bool
	Err     error
}

func (e *GatewayError) Error() string {
	if e.Timeout {
		return fmt.Sprintf("payment gateway did not answer in time: %v", e.Err)
	}
	return fmt.Sprintf("payment gateway request failed: %v", e.Err)
}

func (e *GatewayError) Unwrap() error { return e.Err }

// ─── Phone helpers ────────────────────────────────────────────────────────────

// NormalizeMpesaPhone converts 07XXXXXXXX / +2547XXXXXXXX → 2547XXXXXXXX.
func NormalizeMpesaPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	phone = strings.TrimPrefix(phone, "+")
	if strings.HasPrefix(phone, "0") {
		phone = "254" + phone[1:]
	}
	return phone
}

// MaskMpesaPhone redacts the middle of a phone number for logging, keeping
// only the first 6 and last 3 digits visible (e.g. "254712345678" ->
// "254712***678"). Too short to mask safely -> "***".
func MaskMpesaPhone(phone string) string {
	if len(phone) <= 9 {
		return "***"
	}
	return phone[:6] + "***" + phone[len(phone)-3:]
}

// msisdnDigits finds runs of digits so each run can be checked on its own.
var msisdnDigits = regexp.MustCompile(`[0-9]+`)

// maskIfMsisdn masks a digit run that is a Kenyan phone number (254XXXXXXXXX or
// 07XXXXXXXX / 01XXXXXXXX) and returns any other run unchanged, so receipts,
// amounts, dates and gateway ids stay readable.
func maskIfMsisdn(run string) string {
	switch {
	case len(run) == 12 && strings.HasPrefix(run, "254"):
		return MaskMpesaPhone(run)
	case len(run) == 10 && (strings.HasPrefix(run, "07") || strings.HasPrefix(run, "01")):
		return MaskMpesaPhone(run)
	default:
		return run
	}
}

// RedactMpesaBody masks every Kenyan phone number in a gateway reply so the full
// number never reaches a log line or the stored audit copy. A valid JSON body is
// walked and re-encoded (phone numbers sent as JSON numbers become masked
// strings, so the result is still valid JSON); anything else is masked as text.
func RedactMpesaBody(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc interface{}
	if err := dec.Decode(&doc); err == nil && !dec.More() {
		if out, err := json.Marshal(redactMpesaValue(doc)); err == nil {
			return out
		}
	}
	return []byte(msisdnDigits.ReplaceAllStringFunc(string(raw), maskIfMsisdn))
}

func redactMpesaValue(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, val := range t {
			t[k] = redactMpesaValue(val)
		}
		return t
	case []interface{}:
		for i, val := range t {
			t[i] = redactMpesaValue(val)
		}
		return t
	case string:
		return msisdnDigits.ReplaceAllStringFunc(t, maskIfMsisdn)
	case json.Number:
		if masked := maskIfMsisdn(t.String()); masked != t.String() {
			return masked
		}
		return t
	default:
		return v
	}
}

// ConnectionNeverEstablished reports whether a transport error happened before
// any request bytes could have been sent: the TCP connection to the gateway was
// never opened (dial failure) or its name could not be resolved. A reset, EOF,
// TLS or read failure after dialing is NOT included: the request may have been
// delivered.
func ConnectionNeverEstablished(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}

// ─── Sending ──────────────────────────────────────────────────────────────────

// SendGatewayPayment asks the payment gateway to prompt the customer and WAITS
// for the result (the gateway answers once the customer has paid, cancelled or
// timed out). It never calls Safaricom directly.
//
//   - phone:       payer's phone in any Kenyan format (07XX, +2547XX, 2547XX)
//   - amountKES:   integer amount in Kenya Shillings
//   - reference:   accountReference (max 12 chars)
//   - description: description shown to the customer (max 13 chars)
//
// shortCode is the receiving till (MPESA_TILL_NUMBER); businessShortCode is our
// own code (MPESA_SHORTCODE).
func SendGatewayPayment(phone string, amountKES int64, reference, description string) (*GatewayPaymentResult, error) {
	return SendGatewayPaymentTo(nil, phone, amountKES, reference, description)
}

// GatewayReceiver names a receiver other than the environment till: another till or paybill.
// ShortCode is the receiving code; TransactionType is "CustomerBuyGoodsOnline" (till, the default) or
// "CustomerPayBillOnline" (paybill). A nil receiver, or an empty ShortCode, keeps MPESA_TILL_NUMBER.
type GatewayReceiver struct {
	ShortCode       string
	TransactionType string
}

// SendGatewayPaymentTo is SendGatewayPayment with an optional receiver (see GatewayReceiver).
// businessShortCode is always our own MPESA_SHORTCODE.
func SendGatewayPaymentTo(recv *GatewayReceiver, phone string, amountKES int64, reference, description string) (*GatewayPaymentResult, error) {
	shortCode := strings.TrimSpace(os.Getenv("MPESA_TILL_NUMBER"))
	transactionType := "CustomerBuyGoodsOnline"
	if recv != nil {
		if sc := strings.TrimSpace(recv.ShortCode); sc != "" {
			shortCode = sc
		}
		if tt := strings.TrimSpace(recv.TransactionType); tt != "" {
			transactionType = tt
		}
	}
	businessShortCode := strings.TrimSpace(os.Getenv("MPESA_SHORTCODE"))
	if shortCode == "" || businessShortCode == "" {
		return nil, fmt.Errorf("MPESA_TILL_NUMBER or MPESA_SHORTCODE not configured")
	}

	phone = NormalizeMpesaPhone(phone)

	// Safaricom field length limits still apply behind the gateway.
	if len(reference) > 12 {
		reference = reference[:12]
	}
	if len(description) > 13 {
		description = description[:13]
	}

	payload := map[string]interface{}{
		"amount":            strconv.FormatInt(amountKES, 10),
		"accountReference":  reference,
		"description":       description,
		"phoneNumber":       phone,
		"shortCode":         shortCode,
		"transactionType":   transactionType,
		"businessShortCode": businessShortCode,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, &GatewayError{NotSent: true, Err: fmt.Errorf("gateway payload marshal failed: %w", err)}
	}

	maskedPhone := MaskMpesaPhone(phone)
	url := mpesaGatewayURL()
	if realGatewayBlocked(url) {
		return nil, &GatewayError{NotSent: true, Err: fmt.Errorf("the live payment gateway is blocked outside production (set MPESA_ALLOW_REAL_GATEWAY=true to allow it)")}
	}
	fmt.Printf("[mpesa] gateway request: url=%s phone=%s amount=%d reference=%s shortCode=%s businessShortCode=%s\n",
		url, maskedPhone, amountKES, maskGatewayReference(reference), shortCode, businessShortCode)

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, &GatewayError{NotSent: true, Err: fmt.Errorf("gateway request build failed: %w", err)}
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: mpesaGatewayTimeout()}
	resp, err := client.Do(req)
	if err != nil {
		var netErr net.Error
		timedOut := errors.As(err, &netErr) && netErr.Timeout()
		return nil, &GatewayError{Timeout: timedOut, NotSent: ConnectionNeverEstablished(err), Err: err}
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		// The reply started but could not be read: the customer may have paid.
		return nil, &GatewayError{Timeout: true, Err: fmt.Errorf("gateway response read failed: %w", err)}
	}
	fmt.Printf("[mpesa] gateway raw response (http=%d): %s\n", resp.StatusCode, string(RedactMpesaBody(rawBody)))

	result := InterpretGatewayReply(rawBody)
	result.HTTPStatus = resp.StatusCode
	if result.Outcome == GatewayOutcomePending && (resp.StatusCode >= 400 || len(rawBody) == 0) {
		// No usable body. A hard 4xx means the gateway rejected the request outright;
		// anything else (including 408 and 429, which a proxy may send after the
		// request was already forwarded) is "unknown" and left pending by the caller.
		if GatewayHTTPRejected(resp.StatusCode) {
			result.Outcome = GatewayOutcomeFailed
			if result.Message == "" {
				result.Message = fmt.Sprintf("payment gateway rejected the request (HTTP %d)", resp.StatusCode)
			}
		}
	}
	return result, nil
}

// GatewayHTTPRejected reports whether an HTTP status with no usable body means the
// gateway refused the request outright (nothing was sent to the customer). Every
// 4xx is a rejection except 408 (request timeout), 425 and 429 (rate limited):
// those can come from a proxy after the request was already forwarded, so the
// outcome is unknown and the payment stays pending.
func GatewayHTTPRejected(status int) bool {
	if status < 400 || status >= 500 {
		return false
	}
	switch status {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
		return false
	}
	return true
}

// InterpretGatewayReply turns the gateway's JSON into a GatewayPaymentResult.
//
// Keys are read with EXACT spelling from a generic map, never a struct: the
// gateway uses lowercase "status" (text, "00") for the success shape and a
// capital "Status" (number) for the cancel/failure shape, and Go's struct
// decoding is case-insensitive and would collide them. The nested merchantMsg
// block repeats status "00" ("accepted for processing") even on a cancellation;
// it only says the prompt was sent and is never read as payment success.
func InterpretGatewayReply(raw []byte) *GatewayPaymentResult {
	result := &GatewayPaymentResult{Outcome: GatewayOutcomePending, Raw: raw}

	var reply map[string]interface{}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return result
	}

	result.Message = gatewayString(reply["message"])
	result.CheckoutRequestID = gatewayString(reply["checkoutRequestId"])
	result.MerchantRequestID = gatewayString(reply["merchantRequestId"])
	if merchantMsg, ok := reply["merchantMsg"].(map[string]interface{}); ok {
		if result.MerchantRequestID == "" {
			result.MerchantRequestID = gatewayString(merchantMsg["merchantRequestId"])
		}
		if result.CheckoutRequestID == "" {
			result.CheckoutRequestID = gatewayString(merchantMsg["checkoutRequestId"])
		}
	}

	if meta, ok := reply["mpesaMetaData"].(map[string]interface{}); ok {
		if items, ok := meta["Item"].([]interface{}); ok {
			for _, it := range items {
				item, ok := it.(map[string]interface{})
				if !ok {
					continue
				}
				switch gatewayString(item["Name"]) {
				case "MpesaReceiptNumber":
					result.Receipt = gatewayString(item["Value"])
				case "Amount":
					if amount, ok := gatewayNumber(item["Value"]); ok {
						result.Amount = amount
						result.HasAmount = true
					}
				}
			}
		}
	}

	lowerStatus, hasLower := reply["status"]
	capitalStatus, hasCapital := reply["Status"]

	// Success shape: top-level "status" == "00" AND a receipt.
	if hasLower {
		result.Code = gatewayString(lowerStatus)
		if result.Code == "00" {
			if result.Receipt != "" {
				result.Outcome = GatewayOutcomePaid
			}
			// "00" without a receipt is not proof of payment: stays pending.
			return result
		}
		// Any other top-level "status" is the gateway reporting a problem, unless the
		// reply also carries a receipt: that is ambiguous (money may have moved), so
		// it stays pending for the caller to report as unconfirmed, never failed.
		if result.Receipt != "" {
			return result
		}
		result.Outcome = GatewayOutcomeFailed
		if result.Message == "" {
			result.Message = "payment was not completed"
		}
		return result
	}

	// Cancel / failure shape: top-level "Status" as a number.
	if hasCapital {
		result.Code = gatewayString(capitalStatus)
		code, ok := gatewayNumber(capitalStatus)
		if result.Receipt != "" {
			// A reply that carries a receipt but not the agreed success shape is
			// ambiguous: never mark it failed (money may have moved).
			return result
		}
		switch {
		case ok && int(code) == 1032:
			result.Outcome = GatewayOutcomeCancelled
		default:
			// 1, 1037, 2001, 1019 and every other code are failures.
			result.Outcome = GatewayOutcomeFailed
		}
		if result.Message == "" {
			if result.Outcome == GatewayOutcomeCancelled {
				result.Message = "Request Cancelled by user."
			} else {
				result.Message = "payment was not completed"
			}
		}
	}
	return result
}

func gatewayString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", t))
	}
}

func gatewayNumber(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// maskGatewayReference keeps logs free of a full bank account number (the reference of a bank prompt):
// only the last four characters of a longer reference are shown.
func maskGatewayReference(ref string) string {
	if strings.HasPrefix(ref, "INV") || len(ref) <= 4 {
		return ref
	}
	return "****" + ref[len(ref)-4:]
}
