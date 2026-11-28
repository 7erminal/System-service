package api

import (
    "bytes"
    "context"
    "encoding/json"
    "errors"
    "net/http"
    "net/url"
    "os"
    "strings"
    "time"

    "system_service/trace"
)

type Client struct { Request *Request; Type_ string; InternalCustomerOrigin string }

// sameOrigin matches scheme, hostname and port, not suffixes or userinfo.
func sameOrigin(target, allowed string) bool {
    a, e1 := url.Parse(target); b, e2 := url.Parse(allowed)
    return e1 == nil && e2 == nil && a.User == nil && b.User == nil && (a.Scheme == "http" || a.Scheme == "https") && strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host) && a.Host != ""
}

func (c *Client) SendRequest() (*http.Response, error) { return c.SendRequestContext(context.Background()) }
func (c *Client) SendRequestContext(ctx context.Context) (*http.Response, error) {
    u, err := url.Parse(c.Request.BaseURL + c.Request.Path); if err != nil { return nil, err }
    var body *bytes.Reader
    if c.Type_ == "body" { b, err := json.Marshal(c.Request.Params); if err != nil { return nil, err }; body = bytes.NewReader(b) } else { body = bytes.NewReader(nil) }
    if c.Type_ == "params" { q := u.Query(); for k, v := range c.Request.Params { q.Add(k, v) }; u.RawQuery = q.Encode() }
    req, err := http.NewRequestWithContext(ctx, c.Request.Method.String(), u.String(), body); if err != nil { return nil, err }
    for k, v := range c.Request.HeaderField { req.Header.Set(k, v) }
    if c.Type_ == "body" { req.Header.Set("Content-Type", "application/json") }
    // Never trust caller-provided tracing headers, especially for external hosts.
    for _, h := range []string{"X-Request-Id", "X-Trace-Id", "X-Session-Id"} { req.Header.Del(h) }
    allowed := os.Getenv("CUSTOMER_INTERNAL_ORIGIN"); if allowed == "" { allowed = c.InternalCustomerOrigin }
    if sameOrigin(req.URL.String(), allowed) {
        ids := trace.From(ctx)
        if ids.RequestID != "" { req.Header.Set("X-Request-Id", ids.RequestID) }
        if ids.TraceID != "" { req.Header.Set("X-Trace-Id", ids.TraceID) }
        if ids.SessionID != "" { req.Header.Set("X-Session-Id", ids.SessionID) }
    }
    timeout := 10 * time.Second
    if v := os.Getenv("CUSTOMER_HTTP_TIMEOUT"); v != "" { if d, err := time.ParseDuration(v); err == nil && d > 0 { timeout = d } }
    client := &http.Client{Timeout:timeout, CheckRedirect:func(req *http.Request, via []*http.Request) error {
        if len(via) >= 10 { return errors.New("too many redirects") }
        if !sameOrigin(req.URL.String(), allowed) { for _, h := range []string{"X-Request-Id", "X-Trace-Id", "X-Session-Id"} { req.Header.Del(h) } }
        return nil
    }}
    return client.Do(req)
}
