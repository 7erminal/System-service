package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"system_service/internal/observability"

	"github.com/astaxie/beego/httplib"
	beego "github.com/beego/beego/v2/server/web"
	"github.com/msys/go-common/trace"
)

type Client struct {
	Request *Request
	Type_   string
}

// SendRequest retains httplib's parameter encoding, redirects and zero retries.
// The timeout remains alive through response-body consumption, not just headers.
func (c *Client) SendRequest(ctx context.Context) (*http.Response, error) {
	var cancel context.CancelFunc
	if c.Request.Method == GET || c.Request.Method == HEAD {
		ctx, cancel = observability.ReadContext(ctx)
	} else {
		ctx, cancel = observability.WriteContext(ctx)
	}
	beegoRequest := httplib.NewBeegoRequest(
		c.Request.BaseURL+c.Request.Path,
		c.Request.Method.String())
	*beegoRequest.GetRequest() = *beegoRequest.GetRequest().WithContext(ctx)
	for key, value := range c.Request.HeaderField {
		beegoRequest.Header(key, value)
	}
	// RoundTrip runs again on EVERY redirect hop, including same-host redirects.
	// Headers copied from a previous hop are always stripped before allowlisting.
	beegoRequest.SetTransport(forwardingTransport{
		base: &http.Transport{ // match httplib's existing dial/read-write limits
			Dial: httplib.TimeoutDialer(60*time.Second, 60*time.Second), MaxIdleConnsPerHost: 100,
		},
		hosts: internalHosts(),
	})
	if c.Type_ == "params" {
		for key, value := range c.Request.Params {
			beegoRequest.Param(key, value)
		}
	} else if c.Type_ == "body" {
		beegoRequest.JSONBody(c.Request.Params)
	}
	res, err := beegoRequest.Response()
	if err != nil {
		cancel()
		return nil, err
	}
	res.Body = &cancelBody{ReadCloser: res.Body, cancel: cancel}
	return res, nil
}

// Explicit exact authorities, including ports. Empty configuration denies all
// trace forwarding; it does not block the call itself. No suffix/wildcard match.
func internalHosts() map[string]bool {
	value, set := os.LookupEnv("TRACE_INTERNAL_HOSTS")
	if !set {
		value = beego.AppConfig.DefaultString("trace_internal_hosts", "")
	}
	hosts := make(map[string]bool)
	for _, host := range strings.Split(value, ",") {
		host = strings.ToLower(strings.TrimSpace(host))
		u, err := url.Parse("http://" + host)
		if err == nil && u.Host == host && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && host != "" {
			hosts[host] = true
		}
	}
	return hosts
}

type forwardingTransport struct {
	base  http.RoundTripper
	hosts map[string]bool
}

func (t forwardingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	// Delete case-insensitively even if a caller constructed a noncanonical map.
	for key := range r.Header {
		if strings.EqualFold(key, trace.HeaderRequestID) || strings.EqualFold(key, trace.HeaderTraceID) || strings.EqualFold(key, trace.HeaderSessionID) {
			delete(r.Header, key)
		}
	}
	if r.URL.User == nil && (r.URL.Scheme == "http" || r.URL.Scheme == "https") && t.hosts[strings.ToLower(r.URL.Host)] {
		ids := trace.FromContext(r.Context())
		trace.ApplyToHeader(r.Header, trace.IDs{
			RequestID: trace.SanitizeHeader(trace.HeaderRequestID, ids.RequestID),
			TraceID:   trace.SanitizeHeader(trace.HeaderTraceID, ids.TraceID),
			SessionID: trace.SanitizeHeader(trace.HeaderSessionID, ids.SessionID),
		})
	}
	return t.base.RoundTrip(r)
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}
