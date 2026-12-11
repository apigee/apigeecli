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
	"encoding/json"
	"internal/clilog"
	"os"
	"os/user"
	"path"
	"time"
)

const (
	apigeecliFile = "config.json"
	apigeecliPath = ".apigeecli"
)

// homeDirOverride replaces the user's home directory when locating the
// preferences file. It is empty in normal use and set only by tests.
var homeDirOverride string

// SetPreferencesHomeDir makes the preferences file resolve under dir instead
// of the current user's home directory. Pass "" to restore the default.
// Intended for tests, which must not read or write the real ~/.apigeecli.
func SetPreferencesHomeDir(dir string) {
	homeDirOverride = dir
}

func preferencesHomeDir() (string, error) {
	if homeDirOverride != "" {
		return homeDirOverride, nil
	}
	usr, err := user.Current()
	if err != nil {
		return "", err
	}
	return usr.HomeDir, nil
}

type apigeeCLI struct {
	Token     string `json:"token,omitempty"`
	LastCheck string `json:"lastCheck,omitempty"`
	Org       string `json:"defaultOrg,omitempty"`
	ProxyURL  string `json:"proxyUrl,omitempty"`
	GithubURL string `json:"githubURL,omitempty"`
	Nocheck   bool   `json:"nocheck,omitempty" default:"false"`
	Region    string `json:"region,omitempty"`
}

var cliPref *apigeeCLI //= apigeeCLI{}

func ReadPreferencesFile() (err error) {
	cliPref = new(apigeeCLI)

	homeDir, err := preferencesHomeDir()
	if err != nil {
		clilog.Debug.Println(err)
		return err
	}

	prefFile, err := os.ReadFile(path.Join(homeDir, apigeecliPath, apigeecliFile))
	if err != nil {
		clilog.Debug.Println("Cached preferences was not found")
		return err
	}

	err = json.Unmarshal(prefFile, &cliPref)
	clilog.Debug.Printf("Token %s, lastCheck: %s", cliPref.Token, cliPref.LastCheck)
	clilog.Debug.Printf("DefaultOrg %s", cliPref.Org)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return DeletePreferencesFile()
	}

	if cliPref.ProxyURL != "" {
		SetProxyURL(cliPref.ProxyURL)
	}

	if cliPref.GithubURL != "" {
		SetGithubURL(cliPref.GithubURL)
	}

	if cliPref.Region != "" {
		SetRegion(cliPref.Region)
	}

	if cliPref.Org != "" {
		SetProjectID(cliPref.Org)
		return SetApigeeOrg(cliPref.Org)
	}

	return nil
}

func DeletePreferencesFile() (err error) {
	homeDir, err := preferencesHomeDir()
	if err != nil {
		clilog.Debug.Println(err)
		return err
	}
	if _, err := os.Stat(path.Join(homeDir, apigeecliPath, apigeecliFile)); os.IsNotExist(err) {
		clilog.Debug.Println(err)
		return err
	}
	return os.Remove(path.Join(homeDir, apigeecliPath, apigeecliFile))
}

func WriteToken(token string) (err error) {
	if IsSkipCache() {
		return nil
	}

	clilog.Debug.Println("Cache access token: ", token)
	cliPref.Token = token

	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func GetToken() (token string) {
	return cliPref.Token
}

func GetLastCheck() (lastCheck string) {
	return cliPref.LastCheck
}

func GetNoCheck() bool {
	return cliPref.Nocheck
}

func SetNoCheck(nocheck bool) (err error) {
	clilog.Debug.Println("Nocheck set to: ", nocheck)
	cliPref.Nocheck = nocheck

	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func TestAndUpdateLastCheck() (updated bool, err error) {
	currentTime := time.Now()
	currentDate := currentTime.Format("01-02-2006")
	if currentDate == cliPref.LastCheck {
		return true, nil
	}

	cliPref.LastCheck = currentDate

	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Warning.Printf("Error marshalling: %v\n", err)
		return false, err
	}
	clilog.Debug.Println("Writing ", string(data))
	if err = WritePerferencesFile(data); err != nil {
		return false, err
	}

	return false, nil
}

func GetDefaultOrg() (org string) {
	return cliPref.Org
}

func WriteDefaultOrg(org string) (err error) {
	clilog.Debug.Println("Default org: ", org)
	cliPref.Org = org
	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func SetProxy(url string) (err error) {
	if url == "" {
		return nil
	}

	cliPref.ProxyURL = url
	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func SetGithubURL(url string) (err error) {
	if url == "" {
		return nil
	}

	cliPref.GithubURL = url
	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func GetGithubURL() string {
	return cliPref.GithubURL
}

func WriteDefaultRegion(r string) (err error) {
	clilog.Debug.Println("Default control plane region: ", r)
	cliPref.Region = r
	data, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Debug.Printf("Error marshalling: %v\n", err)
		return err
	}
	clilog.Debug.Println("Writing ", string(data))
	return WritePerferencesFile(data)
}

func GetPreferences() (err error) {
	output, err := json.Marshal(&cliPref)
	if err != nil {
		clilog.Error.Println(err)
		return err
	}

	return PrettyPrint("json", output)
}

// WritePreferencesFile
func WritePerferencesFile(payload []byte) (err error) {
	homeDir, err := preferencesHomeDir()
	if err != nil {
		clilog.Warning.Println(err)
		return err
	}
	_, err = os.Stat(path.Join(homeDir, apigeecliPath, apigeecliFile))
	if err == nil {
		return WriteByteArrayToFile(path.Join(homeDir, apigeecliPath, apigeecliFile), false, payload)
	} else if os.IsNotExist(err) {
		if err = os.MkdirAll(path.Join(homeDir, apigeecliPath), 0o755); err != nil {
			return err
		}
		return WriteByteArrayToFile(path.Join(homeDir, apigeecliPath, apigeecliFile), false, payload)
	} else if err != nil {
		clilog.Warning.Println(err)
		return err
	}
	return nil
}
