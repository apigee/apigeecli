package developers

import (
	"internal/apiclient"
	"internal/clilog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// setupBenchClient points the global apiclient at a mock server.
// clienttest.SetupMockClient needs *testing.T, so the setup is repeated here.
func setupBenchClient(b *testing.B, handler http.Handler) {
	b.Helper()
	srv := httptest.NewServer(handler)
	clilog.Init(false, false, true, true)
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:        "test-org",
		Env:        "test-env",
		Token:      "test-token",
		ProjectID:  "test-project",
		TokenCheck: true,
		NoOutput:   true,
	})
	apiclient.SetApigeeBaseURL(srv.URL + "/v1/organizations/")
	apiclient.SetHTTPClient(srv.Client())
	b.Cleanup(func() {
		srv.Close()
		apiclient.SetApigeeBaseURL("")
		apiclient.SetHTTPClient(nil)
	})
}

func BenchmarkCreate(b *testing.B) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"email":"a@example.com","firstName":"A","lastName":"B","userName":"ab"}`))
	})
	setupBenchClient(b, mux)
	attrs := map[string]string{"k": "v"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Create("a@example.com", "A", "B", "ab", attrs); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkList(b *testing.B) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"developer":[{"email":"a@example.com"},{"email":"b@example.com"}]}`))
	})
	setupBenchClient(b, mux)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := List(-1, false, "", "", "", false); err != nil {
			b.Fatal(err)
		}
	}
}
