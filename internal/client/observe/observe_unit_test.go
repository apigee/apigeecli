// Copyright 2024 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package observe

import (
	"internal/apiclient"
	"internal/client/clienttest"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// obsBase is the path produced by GetAPIObserveURL() once the region is set.
const obsBase = "/v1alpha/projects/test-project/locations/us-central1"

// rewriteTransport redirects every request to the mock server, because
// GetAPIObserveURL() is hardcoded to apim.googleapis.com and has no override.
type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme = rt.target.Scheme
	r2.URL.Host = rt.target.Host
	return rt.base.RoundTrip(r2)
}

func setupObserve(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := clienttest.SetupMockClient(t, handler)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	// The cleanup registered by SetupMockClient resets the region.
	apiclient.SetRegion("us-central1")
	apiclient.SetHTTPClient(&http.Client{Transport: rewriteTransport{target: target, base: srv.Client().Transport}})
	return srv
}

func TestUnitCreateObservationJob(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.URL.Query().Get("observationJobId"); got != "job1" {
			t.Errorf("observationJobId = %q, want job1", got)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"sources"`) || !strings.Contains(string(b), "src1") {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"operations/1"}`))
	})
	setupObserve(t, mux)

	resp, err := CreateObservationJob("job1", []string{"src1", "src2"})
	if err != nil {
		t.Fatalf("CreateObservationJob returned error: %v", err)
	}
	if !strings.Contains(string(resp), "operations/1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateObservationJobNoSources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if len(b) != 0 {
			t.Errorf("expected empty body, got %s", b)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	setupObserve(t, mux)

	if _, err := CreateObservationJob("job1", nil); err != nil {
		t.Fatalf("CreateObservationJob returned error: %v", err)
	}
}

func TestUnitCreateObservationJobError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	setupObserve(t, mux)

	if _, err := CreateObservationJob("job1", nil); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

func TestUnitGetObservationJob(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs/job1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"job1"}`))
	})
	setupObserve(t, mux)

	resp, err := GetObservationJob("job1")
	if err != nil {
		t.Fatalf("GetObservationJob returned error: %v", err)
	}
	if !strings.Contains(string(resp), "job1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetObservationJobError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	setupObserve(t, mux)

	if _, err := GetObservationJob("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDeleteObservationJob(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs/job1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	setupObserve(t, mux)

	if _, err := DeleteObservationJob("job1"); err != nil {
		t.Fatalf("DeleteObservationJob returned error: %v", err)
	}
}

func TestUnitListObservationJobs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		q := r.URL.Query()
		if q.Get("pageSize") != "5" || q.Get("pageToken") != "tok" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"observationJobs":[{"name":"job1"}]}`))
	})
	setupObserve(t, mux)

	resp, err := ListObservationJobs(5, "tok")
	if err != nil {
		t.Fatalf("ListObservationJobs returned error: %v", err)
	}
	if !strings.Contains(string(resp), "job1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListObservationJobsNoPaging(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	setupObserve(t, mux)

	if _, err := ListObservationJobs(-1, ""); err != nil {
		t.Fatalf("ListObservationJobs returned error: %v", err)
	}
}

func TestUnitEnableDisableObservationJob(t *testing.T) {
	mux := http.NewServeMux()
	var paths []string
	mux.HandleFunc(obsBase+"/observationJobs/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte(`{}`))
	})
	setupObserve(t, mux)

	if _, err := EnableObservationJob("job1"); err != nil {
		t.Fatalf("EnableObservationJob returned error: %v", err)
	}
	if _, err := DisableObservationJob("job1"); err != nil {
		t.Fatalf("DisableObservationJob returned error: %v", err)
	}
	want := []string{obsBase + "/observationJobs/job1:enable", obsBase + "/observationJobs/job1:disable"}
	if len(paths) != 2 || paths[0] != want[0] || paths[1] != want[1] {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestUnitGetApiObservation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs/job1/apiObservations/obs1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"obs1"}`))
	})
	setupObserve(t, mux)

	resp, err := GetApiObservation("obs1", "job1")
	if err != nil {
		t.Fatalf("GetApiObservation returned error: %v", err)
	}
	if !strings.Contains(string(resp), "obs1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListApiObservations(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationJobs/job1/apiObservations", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.URL.Query().Get("pageSize"); got != "20" {
			t.Errorf("pageSize = %q, want 20", got)
		}
		_, _ = w.Write([]byte(`{"apiObservations":[{"name":"obs1"}]}`))
	})
	setupObserve(t, mux)

	resp, err := ListApiObservations("job1", 20, "")
	if err != nil {
		t.Fatalf("ListApiObservations returned error: %v", err)
	}
	if !strings.Contains(string(resp), "obs1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateObservationSource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationSources", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.URL.Query().Get("observationSourceId"); got != "src1" {
			t.Errorf("observationSourceId = %q, want src1", got)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "gclbObservationSource") || !strings.Contains(string(b), "net1") {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"operations/2"}`))
	})
	setupObserve(t, mux)

	resp, err := CreateObservationSource("src1", map[string]string{"net1": "subnet1"})
	if err != nil {
		t.Fatalf("CreateObservationSource returned error: %v", err)
	}
	if !strings.Contains(string(resp), "operations/2") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetObservationSource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationSources/src1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"src1"}`))
	})
	setupObserve(t, mux)

	resp, err := GetObservationSource("src1")
	if err != nil {
		t.Fatalf("GetObservationSource returned error: %v", err)
	}
	if !strings.Contains(string(resp), "src1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteObservationSource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationSources/src1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	setupObserve(t, mux)

	if _, err := DeleteObservationSource("src1"); err != nil {
		t.Fatalf("DeleteObservationSource returned error: %v", err)
	}
}

func TestUnitListObservationSources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(obsBase+"/observationSources", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"observationSources":[{"name":"src1"}]}`))
	})
	setupObserve(t, mux)

	resp, err := ListObservationSources(-1, "")
	if err != nil {
		t.Fatalf("ListObservationSources returned error: %v", err)
	}
	if !strings.Contains(string(resp), "src1") {
		t.Errorf("unexpected response: %s", resp)
	}
}
