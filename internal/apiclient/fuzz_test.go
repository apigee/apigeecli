// Copyright 2020 Google LLC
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

package apiclient

import (
	"testing"
)

func FuzzPrettifyJSON(f *testing.F) {
	f.Add([]byte(`{"a":1}`))
	f.Add([]byte(`[1,2,3]`))
	f.Add([]byte(``))
	f.Add([]byte(`{"a":`))
	f.Add([]byte("\x00\xff"))
	f.Fuzz(func(t *testing.T, body []byte) {
		out, err := PrettifyJSON(body)
		if err == nil && out == nil {
			t.Errorf("nil output without error for %q", body)
		}
	})
}

func FuzzGetErrorMessage(f *testing.F) {
	f.Add(200)
	f.Add(400)
	f.Add(404)
	f.Add(503)
	f.Add(-1)
	f.Fuzz(func(t *testing.T, code int) {
		if getErrorMessage(code) == "" {
			t.Errorf("empty error message for status %d", code)
		}
	})
}

func FuzzGetRequest(f *testing.F) {
	f.Add("https://apigee.googleapis.com/v1/organizations", "GET")
	f.Add("https://example.com", "POST")
	f.Add("https://example.com", "PUT")
	f.Add("https://example.com", "PATCH")
	f.Add("https://example.com", "DELETE")
	f.Add("://bad url", "POST")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, url, method string) {
		unitSetup()
		req, err := getRequest([]string{url, "{}", method})
		if err == nil && req == nil {
			t.Errorf("nil request without error for url %q method %q", url, method)
		}
	})
}
