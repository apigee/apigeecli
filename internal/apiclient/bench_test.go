package apiclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const benchJSON = `{"name":"test","developers":[{"email":"a@example.com","firstName":"A","lastName":"B","attributes":[{"name":"k","value":"v"}]},{"email":"c@example.com","firstName":"C","lastName":"D","attributes":[]}]}`

func BenchmarkHttpClientGet(b *testing.B) {
	unitSetup()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(benchJSON))
	}))
	defer srv.Close()

	origClient := ApigeeAPIClient
	origOpts := *options
	ApigeeAPIClient = &RateLimitedHTTPClient{client: srv.Client(), Ratelimiter: noAPIRateLimit}
	options.Token = "test-token"
	defer func() {
		ApigeeAPIClient = origClient
		*options = origOpts
	}()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := HttpClient(srv.URL); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPrettifyJSON(b *testing.B) {
	body := []byte(benchJSON)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := PrettifyJSON(body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHandleResponse(b *testing.B) {
	unitSetup()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(benchJSON)),
		}
		b.StartTimer()
		if _, err := handleResponse(resp); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetApigeeBaseURL(b *testing.B) {
	unitSetup()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if GetApigeeBaseURL() == "" {
			b.Fatal("empty base URL")
		}
	}
}
