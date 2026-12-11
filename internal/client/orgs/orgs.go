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

package orgs

import (
	"encoding/json"
	"fmt"
	"internal/apiclient"
	"internal/clilog"
	"net/url"
	"path"
)

var analyticsRegions = [...]string{
	"asia-east1", "asia-east1", "asia-northeast1", "asia-southeast1",
	"europe-west1", "us-central1", "us-east1", "us-east4", "us-west1", "australia-southeast1",
	"europe-west2",
}

// OrgProperty contains an individual org flag or property
type orgProperty struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

// OrgProperties stores all the org feature flags and properties
type orgProperties struct {
	Property []orgProperty `json:"property,omitempty"`
}

type organization struct {
	Name                             string        `json:"name,omitempty"`
	DisplayName                      string        `json:"displayName,omitempty"`
	Description                      string        `json:"description,omitempty"`
	CreatedAt                        string        `json:"createdAt,omitempty"`
	LastModifiedAt                   string        `json:"lastModifiedAt,omitempty"`
	Environments                     []string      `json:"environments,omitempty"`
	Properties                       orgProperties `json:"properties,omitempty"`
	AnalyticsRegion                  string        `json:"analyticsRegion,omitempty"`
	AuthorizedNetwork                string        `json:"authorizedNetwork,omitempty"`
	RuntimeType                      string        `json:"runtimeType,omitempty"`
	SubscriptionType                 string        `json:"subscriptionType,omitempty"`
	CaCertificate                    string        `json:"caCertificate,omitempty"`
	RuntimeEncryptionKeyName         string        `json:"runtimeDatabaseEncryptionKeyName,omitempty"`
	ProjectId                        string        `json:"projectId,omitempty"`
	State                            string        `json:"state,omitempty"`
	BillingType                      string        `json:"billingType,omitempty"`
	AddOnsConfig                     addonsConfig  `json:"addonsConfig,omitempty"`
	ApiConsumerDataEncryptionKeyName string        `json:"apiConsumerDataEncryptionKeyName,omitempty"`
	ControlPlaneEncryptionKeyName    string        `json:"controlPlaneEncryptionKeyName,omitempty"`
	ApiConsumerDataLocation          string        `json:"apiConsumerDataLocation,omitempty"`
	ApigeeProjectId                  string        `json:"apigeeProjectId,omitempty"`
	DisableVpcPeering                bool          `json:"disableVpcPeering,omitempty"`
	SubscriptionPlan                 string        `json:"subscriptionPlan,omitempty"`
}

type addonsConfig struct {
	AdvancedApiOpsConfig      addon `json:"advancedApiOpsConfig,omitempty"`
	IntegrationConfig         addon `json:"integrationConfig,omitempty"`
	MonetizationConfig        addon `json:"monetizationConfig,omitempty"`
	ConnectorsPlatformConfig  addon `json:"connectorsPlatformConfig,omitempty"`
	AdvancedApiSecurityConfig addon `json:"apiSecurityConfig,omitempty"`
	AnalyticsConfig           addon `json:"analyticsConfig,omitempty"`
}

type addon struct {
	Enabled bool `json:"enabled,omitempty"`
}

func validRegion(region string) bool {
	for _, r := range analyticsRegions {
		if region == r {
			return true
		}
	}
	return false
}

// Create
func Create(description string, analyticsRegion string, authorizedNetwork string,
	disableVpcPeering bool, runtimeType string, billingType string, runtimeDatabaseEncryptionKeyName string,
	portalDisabled bool, apiConsumerDataEncryptionKeyName string, controlPlaneEncryptionKeyName string,
	apiConsumerDataLocation string,
) (respBody []byte, err error) {
	if !validRegion(analyticsRegion) {
		return respBody, fmt.Errorf("invalid analytics region."+
			" Analytics region must be one of : %v", analyticsRegions)
	}

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())

	u.Path = path.Join(u.Path)
	q := u.Query()
	q.Set("parent", "projects/"+apiclient.GetProjectID())
	u.RawQuery = q.Encode()

	type createOrgRequest struct {
		Name                             string  `json:"name"`
		AnalyticsRegion                  string  `json:"analyticsRegion"`
		RuntimeType                      string  `json:"runtimeType"`
		Description                      string  `json:"description,omitempty"`
		PortalDisabled                   bool    `json:"portalDisabled,omitempty"`
		DisableVpcPeering                *bool   `json:"disableVpcPeering,omitempty"`
		AuthorizedNetwork                string  `json:"authorizedNetwork,omitempty"`
		RuntimeDatabaseEncryptionKeyName *string `json:"runtimeDatabaseEncryptionKeyName,omitempty"`
		ApiConsumerDataEncryptionKeyName string  `json:"apiConsumerDataEncryptionKeyName,omitempty"`
		ControlPlaneEncryptionKeyName    string  `json:"controlPlaneEncryptionKeyName,omitempty"`
		ApiConsumerDataLocation          string  `json:"apiConsumerDataLocation,omitempty"`
		BillingType                      string  `json:"billingType,omitempty"`
	}

	orgPayload := createOrgRequest{
		Name:            apiclient.GetApigeeOrg(),
		AnalyticsRegion: analyticsRegion,
		RuntimeType:     runtimeType,
		Description:     description,
		PortalDisabled:  portalDisabled,
		BillingType:     billingType,
	}

	if runtimeType == "CLOUD" {
		if !disableVpcPeering && authorizedNetwork == "" {
			return nil, fmt.Errorf("authorizedNetwork must be passed when VPC Peering is disabled")
		}
		orgPayload.DisableVpcPeering = &disableVpcPeering
		if !disableVpcPeering {
			orgPayload.AuthorizedNetwork = authorizedNetwork
		}
		orgPayload.RuntimeDatabaseEncryptionKeyName = &runtimeDatabaseEncryptionKeyName
		orgPayload.ApiConsumerDataEncryptionKeyName = apiConsumerDataEncryptionKeyName
		orgPayload.ControlPlaneEncryptionKeyName = controlPlaneEncryptionKeyName
		orgPayload.ApiConsumerDataLocation = apiConsumerDataLocation
	}

	payloadBytes, err := json.Marshal(orgPayload)
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)
	respBody, err = apiclient.HttpClient(u.String(), payload)
	return respBody, err
}

// Get
func Get() (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// Delete
func Delete(retension string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	if retension != "" {
		q := u.Query()
		q.Set("retention", retension)
		u.RawQuery = q.Encode()
	}
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())
	respBody, err = apiclient.HttpClient(u.String(), "", "DELETE")
	return respBody, err
}

// GetOrgField
func GetOrgField(key string) (value string, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())

	orgBody, err := apiclient.HttpClient(u.String())
	if err != nil {
		return "", err
	}

	var orgMap map[string]interface{}
	err = json.Unmarshal(orgBody, &orgMap)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%v", orgMap[key]), nil
}

// GetAddOn
func GetAddOn(addon string) (enabled bool) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())

	apiclient.DisableCmdPrintHttpResponse()
	defer apiclient.SetPrintOutput(apiclient.GetCmdPrintHttpResponseSetting())

	orgBody, err := apiclient.HttpClient(u.String())
	if err != nil {
		return false
	}
	o := organization{}
	err = json.Unmarshal(orgBody, &o)
	if err != nil {
		return false
	}
	switch addon {
	case "advancedApiOpsConfig":
		return o.AddOnsConfig.AdvancedApiOpsConfig.Enabled
	case "integrationConfig":
		return o.AddOnsConfig.IntegrationConfig.Enabled
	case "monetizationConfig":
		return o.AddOnsConfig.MonetizationConfig.Enabled
	case "apiSecurityConfig":
		return o.AddOnsConfig.AdvancedApiSecurityConfig.Enabled
	case "connectorsPlatformConfig":
		return o.AddOnsConfig.ConnectorsPlatformConfig.Enabled
	case "analyticsConfig":
		return o.AddOnsConfig.AnalyticsConfig.Enabled
	default:
		return false
	}
}

// List
func List() (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// GetDeployedIngressConfig
func GetDeployedIngressConfig(view bool) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	if view {
		q := u.Query()
		q.Set("view", "full")
		u.RawQuery = q.Encode()
	}
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "deployedIngressConfig")
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// GetlDeployments
func GetDeployments(sharedflows bool) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	if sharedflows {
		q := u.Query()
		q.Set("sharedFlows", "true")
		u.RawQuery = q.Encode()
	}
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "deployments")
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// GetAllDeployments
func GetAllDeployments() (respBody []byte, err error) {
	apiclient.ClientPrintHttpResponse.Set(false)
	proxiesResponse, err := GetDeployments(false)
	if err != nil {
		return nil, err
	}

	sharedFlowsResponse, err := GetDeployments(true)
	if err != nil {
		return nil, err
	}

	payloadBytes, err := json.Marshal(struct {
		Proxies     json.RawMessage `json:"proxies"`
		SharedFlows json.RawMessage `json:"sharedFlows"`
	}{Proxies: proxiesResponse, SharedFlows: sharedFlowsResponse})
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
	err = apiclient.PrettyPrint("json", []byte(payload))
	return []byte(payload), err
}

// SetOrgProperty is used to set org properties
func SetOrgProperty(name string, value string) (err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())
	// get org details
	apiclient.ClientPrintHttpResponse.Set(false)
	orgBody, err := apiclient.HttpClient(u.String())
	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
	if err != nil {
		return err
	}

	org := organization{}
	err = json.Unmarshal(orgBody, &org)
	if err != nil {
		return err
	}

	// check if the property exists
	found := false
	for i, properties := range org.Properties.Property {
		if properties.Name == name {
			clilog.Info.Println("Property found, enabling property")
			org.Properties.Property[i].Value = value
			found = true
			break
		}
	}

	if !found {
		// set the property
		newProp := orgProperty{}
		newProp.Name = name
		newProp.Value = value

		org.Properties.Property = append(org.Properties.Property, newProp)
	}

	newOrgBody, err := json.Marshal(org)
	if err != nil {
		return err
	}

	u, _ = url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())
	_, err = apiclient.HttpClient(u.String(), string(newOrgBody), "PUT")

	return err
}

// Update
func Update(description string, authorizedNetwork string) (respBody []byte, err error) {
	apiclient.ClientPrintHttpResponse.Set(false)
	orgBody, err := Get()
	if err != nil {
		return nil, err
	}
	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())

	org := organization{}
	err = json.Unmarshal(orgBody, &org)
	if err != nil {
		return nil, err
	}

	if description != "" {
		org.Description = description
	}

	if authorizedNetwork != "" {
		org.AuthorizedNetwork = authorizedNetwork
	}

	newOrgBody, err := json.Marshal(org)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg())
	respBody, err = apiclient.HttpClient(u.String(), string(newOrgBody), "PUT")

	return respBody, err
}

// SetAddons
func SetAddons(advancedApiOpsConfig bool, integrationConfig bool, monetizationConfig bool, connectorsConfig bool,
	apiSecurityConfig bool, analyticsConfig bool,
) (respBody []byte, err error) {
	apiclient.ClientPrintHttpResponse.Set(false)

	orgRespBody, err := Get()
	if err != nil {
		clilog.Error.Println("Error fetching org details")
		return nil, err
	}

	org := organization{}
	err = json.Unmarshal(orgRespBody, &org)
	if err != nil {
		return nil, err
	}

	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())

	if !advancedApiOpsConfig && !integrationConfig && !monetizationConfig && !apiSecurityConfig {
		return nil, fmt.Errorf("At least one addon must be enabled")
	}

	type addonsRequest struct {
		AdvancedApiOpsConfig      *addon `json:"advancedApiOpsConfig,omitempty"`
		IntegrationConfig         *addon `json:"integrationConfig,omitempty"`
		MonetizationConfig        *addon `json:"monetizationConfig,omitempty"`
		ConnectorsPlatformConfig  *addon `json:"connectorsPlatformConfig,omitempty"`
		AdvancedApiSecurityConfig *addon `json:"apiSecurityConfig,omitempty"`
		AnalyticsConfig           *addon `json:"analyticsConfig,omitempty"`
	}

	addons := addonsRequest{}
	if advancedApiOpsConfig || org.AddOnsConfig.AdvancedApiOpsConfig.Enabled {
		addons.AdvancedApiOpsConfig = &addon{Enabled: true}
	}

	if integrationConfig || org.AddOnsConfig.IntegrationConfig.Enabled {
		addons.IntegrationConfig = &addon{Enabled: true}
	}

	if monetizationConfig || org.AddOnsConfig.MonetizationConfig.Enabled {
		addons.MonetizationConfig = &addon{Enabled: true}
	}

	if connectorsConfig || org.AddOnsConfig.ConnectorsPlatformConfig.Enabled {
		addons.ConnectorsPlatformConfig = &addon{Enabled: true}
	}

	if apiSecurityConfig || org.AddOnsConfig.AdvancedApiSecurityConfig.Enabled {
		addons.AdvancedApiSecurityConfig = &addon{Enabled: true}
	}

	if analyticsConfig || org.AddOnsConfig.AnalyticsConfig.Enabled {
		addons.AnalyticsConfig = &addon{Enabled: true}
	}

	payloadBytes, err := json.Marshal(struct {
		AddonsConfig addonsRequest `json:"addonsConfig"`
	}{AddonsConfig: addons})
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg()+":setAddons")

	respBody, err = apiclient.HttpClient(u.String(), payload)

	return respBody, err
}
