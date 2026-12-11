// Copyright 2024 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package clienttest

import (
	"internal/apiclient"
	"internal/clilog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// SetupMockClient configures the global apiclient to point at an
// httptest.Server backed by the given handler. It sets up the base URL
// override, injects a test HTTP client, and initializes global state so
// that client-layer functions can be called without a live Apigee org.
//
// Cleanup is registered with t.Cleanup so the server is shut down and
// the base URL is restored when the test finishes.
func SetupMockClient(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(handler)

	// Save the current global state so we can restore it in cleanup.
	savedOrg := apiclient.GetApigeeOrg()
	savedEnv := apiclient.GetApigeeEnv()
	savedToken := apiclient.GetApigeeToken()
	savedProjectID := apiclient.GetProjectID()

	// Keep the preferences file out of the real home directory. Without
	// this, NewApigeeClient loads ~/.apigeecli/config.json, which other
	// test packages running in parallel may be writing.
	apiclient.SetPreferencesHomeDir(t.TempDir())

	// Initialize logging so clilog.Debug/Info/etc. do not panic.
	clilog.Init(false, false, true, true)

	// Set up the global Apigee client options.
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:        "test-org",
		Env:        "test-env",
		Token:      "test-token",
		ProjectID:  "test-project",
		TokenCheck: true,
		NoOutput:   true,
	})

	// Point all API calls at the test server.
	apiclient.SetApigeeBaseURL(srv.URL + "/v1/organizations/")
	apiclient.SetRegistryBaseURL(srv.URL + "/v1/projects/test-project/locations/test-region")

	// Inject the test server's HTTP client.
	apiclient.SetHTTPClient(srv.Client())

	t.Cleanup(func() {
		srv.Close()
		apiclient.SetApigeeBaseURL("")
		apiclient.SetRegistryBaseURL("")
		apiclient.SetHTTPClient(nil)
		apiclient.SetPreferencesHomeDir("")
		// Restore the previous global state so integration tests
		// that run after unit tests are not affected.
		apiclient.ResetOptions(apiclient.ApigeeClientOptions{
			Org:       savedOrg,
			Env:       savedEnv,
			Token:     savedToken,
			ProjectID: savedProjectID,
		})
	})

	return srv
}
