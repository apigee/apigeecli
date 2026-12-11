// Copyright 2023 Google LLC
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

package appgroups

import (
	"encoding/json"
	"fmt"
	"internal/apiclient"
	"net/url"
	"path"
)

// CreateKey
func CreateKey(name string, appName string, consumerKey string, consumerSecret string, expiresInSeconds string, apiProducts []string, scopes []string, attrs map[string]string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())

	if scopes == nil {
		scopes = []string{}
	}

	keyReq := struct {
		Scopes           []string           `json:"scopes"`
		Attributes       []payloadAttribute `json:"attributes,omitempty"`
		ConsumerKey      string             `json:"consumerKey,omitempty"`
		ConsumerSecret   string             `json:"consumerSecret,omitempty"`
		ExpiresInSeconds string             `json:"expiresInSeconds,omitempty"`
	}{
		Scopes:           scopes,
		Attributes:       toPayloadAttributes(attrs),
		ExpiresInSeconds: expiresInSeconds,
	}

	if consumerKey != "" {
		keyReq.ConsumerKey = consumerKey
		keyReq.ConsumerSecret = consumerSecret
	}

	payloadBytes, err := json.Marshal(keyReq)
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys")

	if len(apiProducts) > 0 {
		apiclient.ClientPrintHttpResponse.Set(false)
	}
	respBody, err = apiclient.HttpClient(u.String(), payload)
	if err != nil {
		return respBody, err
	}

	// since the API does not support adding products when creating a key, use a second API call to add products
	if len(apiProducts) > 0 {
		// restore client output setting
		apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
		respBody, err = UpdateKeyProducts(name, appName, consumerKey, apiProducts)
	}

	return respBody, err
}

// GetKey
func GetKey(name string, appName string, key string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys", key)
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// DeleteKey
func DeleteKey(name string, appName string, key string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys", key)
	respBody, err = apiclient.HttpClient(u.String(), "", "DELETE")
	return respBody, err
}

// ManageKey
func ManageKey(name string, appName string, consumerKey string, action string) (respBody []byte, err error) {
	if action != "revoke" && action != "approve" {
		return nil, fmt.Errorf("invalid action. action must be revoke or approve")
	}

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys", consumerKey)
	q := u.Query()
	q.Set("action", action)
	u.RawQuery = q.Encode()
	respBody, err = apiclient.HttpClient(u.String(), "", "POST", "application/octet-stream")

	return respBody, err
}

// UpdateKeyProducts
func UpdateKeyProducts(name string, appName string, consumerKey string, apiProducts []string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())

	if apiProducts == nil {
		apiProducts = []string{}
	}
	payloadBytes, err := json.Marshal(struct {
		APIProducts []string `json:"apiProducts"`
	}{APIProducts: apiProducts})
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys", consumerKey)
	respBody, err = apiclient.HttpClient(u.String(), payload)

	return respBody, err
}

// DeleteKeyProduct
func DeleteKeyProduct(name string, appName string, consumerKey string, productName string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "appgroups", name, "apps", appName, "keys", consumerKey, "apiproducts", productName)
	respBody, err = apiclient.HttpClient(u.String(), "", "DELETE")
	return respBody, err
}
