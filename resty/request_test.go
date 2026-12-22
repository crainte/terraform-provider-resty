package resty

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestProcessBody(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		key      string
		filter   *responseFilter
		wantResp string
		wantID   string
		wantErr  string
	}{
		{name: "empty body", body: "", wantResp: ""},
		{name: "non json", body: "plain text", wantResp: "plain text"},
		{name: "id at default field", body: `{"id": 42, "a": "b"}`, wantResp: `{"a":"b","id":42}`, wantID: "42"},
		// %v used to render this as 1.23456789e+09
		{name: "large numeric id", body: `{"id": 1234567890}`, wantResp: `{"id":1234567890}`, wantID: "1234567890"},
		{name: "map key", body: `{"obj": {"id": "x"}}`, key: "obj", wantResp: `{"id":"x"}`, wantID: "x"},
		{name: "missing key", body: `{"a": 1}`, key: "nope", wantErr: "Response does not contain key: nope"},
		// used to panic: list asserted to map
		{name: "list key without filter", body: `{"items": [1, 2]}`, key: "items", wantResp: `[1,2]`},
		// used to panic on non-object entries; numeric values never matched
		{
			name:     "filter skips scalars and matches numbers",
			body:     `{"items": ["junk", {"n": 1, "id": "a"}, {"n": 2, "id": "b"}]}`,
			key:      "items",
			filter:   &responseFilter{name: "n", value: "2"},
			wantResp: `{"id":"b","n":2}`,
			wantID:   "b",
		},
		{
			name:    "filter no match",
			body:    `{"items": [{"n": 1}]}`,
			key:     "items",
			filter:  &responseFilter{name: "n", value: "9"},
			wantErr: "Response no filter match for: n = 9",
		},
		{name: "scalar key keeps legacy empty object", body: `{"s": "str"}`, key: "s", wantResp: `{}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, id, err := processBody([]byte(tc.body), tc.key, tc.filter, "id", false)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if resp != tc.wantResp {
				t.Errorf("response = %q, want %q", resp, tc.wantResp)
			}
			if id != tc.wantID {
				t.Errorf("id = %q, want %q", id, tc.wantID)
			}
		})
	}
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Basic secret")
	h.Set("X-Api-Key", "secret")
	h.Set("Cookie", "secret")
	h.Set("Accept", "application/json")

	out := redactHeaders(h)
	for _, k := range []string{"Authorization", "X-Api-Key", "Cookie"} {
		if out.Get(k) != "REDACTED" {
			t.Errorf("%s not redacted: %q", k, out.Get(k))
		}
	}
	if out.Get("Accept") != "application/json" {
		t.Errorf("Accept should be kept, got %q", out.Get("Accept"))
	}
	if h.Get("Authorization") != "Basic secret" {
		t.Error("original headers were mutated")
	}

	req, _ := http.NewRequest("GET", "http://example.com", nil)
	req.SetBasicAuth("user", "hunter2")
	if dump := dumpRequest(req); strings.Contains(dump, "aHVudGVyMg") || !strings.Contains(dump, "REDACTED") {
		t.Errorf("basic auth leaked in dump:\n%s", dump)
	}
}

// The first connection is dropped; the retry must resend the full body.
func TestDoWithRetriesReplaysBody(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		b, _ := io.ReadAll(r.Body)
		w.Write(b)
	}))
	defer srv.Close()

	newReq := func() (*http.Request, error) {
		return http.NewRequestWithContext(context.Background(), "POST", srv.URL, strings.NewReader(`{"x":1}`))
	}
	resp, err := doWithRetries(context.Background(), &http.Client{Timeout: 5 * time.Second}, newReq, 1, false, "")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if string(b) != `{"x":1}` {
		t.Fatalf("retry sent body %q, want %q", b, `{"x":1}`)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
}

const testResourceConfigPost = `
resource "resty" "test" {
  url    = "%s/create"
  method = "POST"
  data   = jsonencode({ name = "thing" })
}

data "resty" "test" {
  url = "%s/empty"
}
`

// 201 Created and 204 No Content used to be treated as failures.
func TestResourcePost_201AndDataSource_204(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/create":
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"id": "abc-123"}`)
		case "/empty":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testResourceConfigPost, srv.URL, srv.URL),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("resty.test", "id", "abc-123"),
					resource.TestCheckResourceAttr("resty.test", "response", `{"id":"abc-123"}`),
					resource.TestCheckResourceAttr("data.resty.test", "response", ""),
					func(s *terraform.State) error {
						if s.RootModule().Resources["data.resty.test"].Primary.ID == "" {
							return fmt.Errorf("data source has no ID")
						}
						return nil
					},
				),
			},
		},
	})
}
