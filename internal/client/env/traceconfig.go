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

package env

import (
	"encoding/json"
	"fmt"
	"internal/apiclient"
	"net/url"
	"path"
)

type traceCfg struct {
	Exporter       string      `json:"exporter,omitempty"`
	Endpoint       string      `json:"endpoint,omitempty"`
	SamplingConfig samplingCfg `json:"samplingConfig,omitempty"`
}

type samplingCfg struct {
	Sampler      string  `json:"sampler,omitempty"`
	SamplingRate float64 `json:"samplingRate,omitempty"`
}

// GetTraceConfig
func GetTraceConfig() (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "environments", apiclient.GetApigeeEnv(), "traceConfig")
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// UpdateTraceConfig
func UpdateTraceConfig(exporter string, endpoint string, sampler string, sample_rate string) (respBody []byte, err error) {
	if exporter != "CLOUD_TRACE" && exporter != "JAEGER" {
		return nil, fmt.Errorf("invalid exporter format. Must be CLOUD_TRACE or JAEGER")
	}

	if sampler != "OFF" && sampler != "PROBABILITY" {
		return nil, fmt.Errorf("invalid sampler value. Must be OFF or PROBABILITY")
	}

	cfg := struct {
		Exporter       string         `json:"exporter"`
		Endpoint       string         `json:"endpoint,omitempty"`
		SamplingConfig samplingConfig `json:"sampling_config"`
	}{
		Exporter:       exporter,
		SamplingConfig: samplingConfig{Sampler: sampler, SamplingRate: json.Number(sample_rate)},
	}
	if exporter == "JAEGER" {
		cfg.Endpoint = endpoint
	}

	payloadBytes, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "environments", apiclient.GetApigeeEnv(), "traceConfig")
	respBody, err = apiclient.HttpClient(u.String(), payload, "PATCH")
	return respBody, err
}

func ImportTraceConfig(payload string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "environments", apiclient.GetApigeeEnv(), "traceConfig")
	respBody, err = apiclient.HttpClient(u.String(), payload, "PATCH")
	return respBody, err
}

func DisableTraceConfig() (respBody []byte, err error) {
	var traceRespBody []byte
	var payload []byte

	apiclient.ClientPrintHttpResponse.Set(false)
	if traceRespBody, err = GetTraceConfig(); err != nil {
		return nil, err
	}
	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())

	traceResp := traceCfg{}
	if err = json.Unmarshal(traceRespBody, &traceResp); err != nil {
		return nil, err
	}

	if traceResp.Exporter != "CLOUD_TRACE" && traceResp.Exporter != "JAEGER" {
		return nil, fmt.Errorf("Distributed trace not configured for the environment")
	}

	// disable trace
	traceResp.SamplingConfig.Sampler = "OFF"

	if payload, err = json.Marshal(traceResp); err != nil {
		return nil, err
	}

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "environments", apiclient.GetApigeeEnv(), "traceConfig")
	respBody, err = apiclient.HttpClient(u.String(), string(payload), "PATCH")
	return respBody, err
}

// samplingConfig is the request-side sampling payload. The rate is a
// json.Number so the caller's numeric string is emitted as a JSON number.
type samplingConfig struct {
	Sampler      string      `json:"sampler"`
	SamplingRate json.Number `json:"sampling_rate"`
}
