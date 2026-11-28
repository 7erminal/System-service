package api

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "system_service/trace"
)

func TestForwardOnlyToAllowedCustomerOrigin(t *testing.T) {
    var got http.Header
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone(); w.WriteHeader(204) })); defer server.Close()
    ids := trace.IDs{RequestID:"request_123", TraceID:"trace_123", SessionID:"session_123"}
    ctx := trace.With(context.Background(), ids)
    for _, allowed := range []bool{true, false} {
        t.Setenv("CUSTOMER_INTERNAL_ORIGIN", "")
        origin := "https://external.invalid"; if allowed { origin = server.URL }
        c := Client{Request:NewRequest(server.URL, "/shop", GET), Type_:"params", InternalCustomerOrigin:origin}
        c.Request.HeaderField["X-Request-Id"] = "forged_header"
        res, err := c.SendRequestContext(ctx); if err != nil { t.Fatal(err) }; res.Body.Close()
        want := ""; if allowed { want = ids.RequestID }
        if got.Get("X-Request-Id") != want { t.Fatal(got) }
        if allowed && (got.Get("X-Trace-Id") != ids.TraceID || got.Get("X-Session-Id") != ids.SessionID) { t.Fatal(got) }
        if !allowed && (got.Get("X-Trace-Id") != "" || got.Get("X-Session-Id") != "") { t.Fatal(got) }
    }
}

func TestRedirectDoesNotForwardIDsToExternalHost(t *testing.T) {
    var received http.Header
    external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received = r.Header.Clone(); w.WriteHeader(200) })); defer external.Close()
    internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, external.URL, http.StatusFound) })); defer internal.Close()
    t.Setenv("CUSTOMER_INTERNAL_ORIGIN", "")
    c := Client{Request:NewRequest(internal.URL, "/", GET), Type_:"params", InternalCustomerOrigin:internal.URL}
    ctx := trace.With(context.Background(), trace.IDs{RequestID:"request_123", TraceID:"trace_123", SessionID:"session_123"})
    resp, err := c.SendRequestContext(ctx); if err != nil { t.Fatal(err) }; resp.Body.Close()
    if received.Get("X-Request-Id") != "" || received.Get("X-Trace-Id") != "" || received.Get("X-Session-Id") != "" { t.Fatal(received) }
}
