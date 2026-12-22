package resty

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// maxErrorBodyLen bounds how much of a failed response body is echoed in errors.
const maxErrorBodyLen = 512

// restyRequest performs the configured HTTP request and stores the result.
// It backs resource create/update and data source read.
func restyRequest(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	url := d.Get("url").(string)
	method := d.Get("method").(string)
	data := d.Get("data").(string)
	username := d.Get("username").(string)
	password := d.Get("password").(string)
	debug := d.Get("debug").(bool)
	idField := d.Get("id_field").(string)
	key := d.Get("key").(string)
	timeout := d.Get("timeout").(int)
	retries := d.Get("retries").(int)
	insecure := d.Get("insecure").(bool)

	headers := http.Header{}
	if data != "" {
		headers.Set("Content-Type", "application/json")
	}
	// provider-level headers first, resource headers override them
	if pc, ok := meta.(*ParentClient); ok && pc != nil {
		for k, v := range pc.headers {
			headers.Set(k, v)
		}
	}
	for k, v := range d.Get("headers").(map[string]interface{}) {
		headers.Set(k, v.(string))
	}

	client := newHTTPClient(time.Duration(timeout)*time.Second, insecure)

	newReq := func() (*http.Request, error) {
		var body io.Reader
		if data != "" {
			body = strings.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, body)
		if err != nil {
			return nil, err
		}
		req.Header = headers.Clone()
		if username != "" && password != "" {
			req.SetBasicAuth(username, password)
		}
		return req, nil
	}

	resp, err := doWithRetries(ctx, client, newReq, retries, debug, data)
	if err != nil {
		return diag.FromErr(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return diag.Errorf("Error while reading response body: %s", err)
	}

	if debug {
		log.Printf("[DEBUG] [RESTY] Response:\n%s%s", dumpResponse(resp), body)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return diag.Errorf("HTTP request error. Response code: %d%s", resp.StatusCode, errorBodySuffix(body))
	}

	responseHeaders := make(map[string]interface{}, len(resp.Header))
	for k, v := range resp.Header {
		// Concatenate according to RFC 9110 section 5.3
		responseHeaders[k] = strings.Join(v, ", ")
	}
	if err := d.Set("response_headers", responseHeaders); err != nil {
		return diag.FromErr(err)
	}

	responseStr, id, err := processBody(body, key, filterFrom(d), idField, debug)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("response", responseStr); err != nil {
		return diag.FromErr(err)
	}
	if id == "" {
		id = time.Now().UTC().Format(time.RFC3339Nano)
	}
	d.SetId(id)

	return nil
}

func newHTTPClient(timeout time.Duration, insecure bool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.TLSHandshakeTimeout = 10 * time.Second
	if insecure {
		transport.TLSClientConfig = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, //nolint:gosec // explicitly requested via `insecure`
		}
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

// doWithRetries sends a freshly built request on each attempt so the body is
// replayed correctly. Only transport errors are retried; HTTP error statuses
// are returned to the caller as-is, since retrying a non-idempotent request
// that the server answered could duplicate side effects.
func doWithRetries(ctx context.Context, client *http.Client, newReq func() (*http.Request, error), retries int, debug bool, data string) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * time.Second
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("Error making a request: %w (last error: %v)", ctx.Err(), lastErr)
			case <-time.After(backoff):
			}
		}

		req, err := newReq()
		if err != nil {
			return nil, fmt.Errorf("Error building request: %w", err)
		}
		if debug {
			log.Printf("[DEBUG] [RESTY] Request (attempt %d):\n%s%s", attempt+1, dumpRequest(req), data)
		}

		resp, err := client.Do(req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		log.Printf("[WARN] [RESTY] Error making request (attempt %d of %d): %s", attempt+1, retries+1, err)
	}
	return nil, fmt.Errorf("Error making a request: %w", lastErr)
}

type responseFilter struct {
	name, value string
}

func filterFrom(d *schema.ResourceData) *responseFilter {
	filters := d.Get("filter").([]interface{})
	if len(filters) == 0 || filters[0] == nil {
		return nil
	}
	f := filters[0].(map[string]interface{})
	return &responseFilter{name: f["name"].(string), value: f["value"].(string)}
}

// processBody narrows the response body down via key/filter and returns the
// string to store in `response` plus the ID found at idField (may be empty).
func processBody(body []byte, key string, filter *responseFilter, idField string, debug bool) (string, string, error) {
	if len(body) == 0 {
		return "", "", nil
	}

	var response map[string]interface{}
	if err := json.Unmarshal(body, &response); err != nil {
		log.Printf("[DEBUG] [RESTY] Response body is not a JSON object, storing it verbatim")
		return string(body), "", nil
	}

	var selected interface{} = response
	if key != "" {
		val, ok := response[key]
		if !ok {
			return "", "", fmt.Errorf("Response does not contain key: %s", key)
		}
		switch v := val.(type) {
		case map[string]interface{}:
			selected = v
		case []interface{}:
			if filter != nil {
				match, ok := findInList(v, filter)
				if !ok {
					return "", "", fmt.Errorf("Response no filter match for: %s = %s", filter.name, filter.value)
				}
				selected = match
			} else {
				selected = v
			}
		default:
			// preserve historical behaviour: a scalar key yields an empty object
			log.Printf("[WARN] [RESTY] Key %q points to a %T, not an object or list", key, val)
			selected = map[string]interface{}{}
		}
	}

	out, err := json.Marshal(selected)
	if err != nil {
		return "", "", fmt.Errorf("Error encoding response: %w", err)
	}

	var id string
	if obj, ok := selected.(map[string]interface{}); ok {
		id, err = GetStringAtKey(obj, idField, debug)
		if err != nil {
			log.Printf("[DEBUG] [RESTY] No usable ID at %q, generating one: %s", idField, err)
		}
	}

	return string(out), id, nil
}

// findInList returns the first object in list whose filter.name field
// stringifies to filter.value. Non-object entries are skipped.
func findInList(list []interface{}, filter *responseFilter) (map[string]interface{}, bool) {
	for _, item := range list {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		v, ok := obj[filter.name]
		if !ok || v == nil {
			continue
		}
		if fmt.Sprintf("%v", v) == filter.value {
			return obj, true
		}
	}
	return nil, false
}

func errorBodySuffix(body []byte) string {
	b := strings.TrimSpace(string(body))
	if b == "" {
		return ""
	}
	if len(b) > maxErrorBodyLen {
		b = b[:maxErrorBodyLen] + "..."
	}
	return ": " + b
}

var sensitiveHeaderParts = []string{"auth", "cookie", "token", "secret", "api-key", "apikey", "password"}

func isSensitiveHeader(name string) bool {
	n := strings.ToLower(name)
	for _, p := range sensitiveHeaderParts {
		if strings.Contains(n, p) {
			return true
		}
	}
	return false
}

func redactHeaders(h http.Header) http.Header {
	out := h.Clone()
	for k := range out {
		if isSensitiveHeader(k) {
			out[k] = []string{"REDACTED"}
		}
	}
	return out
}

// dumpRequest renders the request line and headers with credentials redacted.
// The body is not consumed.
func dumpRequest(req *http.Request) string {
	r := req.Clone(req.Context())
	r.Header = redactHeaders(req.Header)
	r.Body = nil
	b, err := httputil.DumpRequest(r, false)
	if err != nil {
		return fmt.Sprintf("<unable to dump request: %s>\n", err)
	}
	return string(b)
}

// dumpResponse renders the status line and headers with credentials redacted.
func dumpResponse(resp *http.Response) string {
	r := *resp
	r.Header = redactHeaders(resp.Header)
	r.Body = io.NopCloser(bytes.NewReader(nil))
	b, err := httputil.DumpResponse(&r, false)
	if err != nil {
		return fmt.Sprintf("<unable to dump response: %s>\n", err)
	}
	return string(b)
}
