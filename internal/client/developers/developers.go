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

package developers

import (
	"encoding/json"
	"errors"
	"fmt"
	"internal/apiclient"
	"internal/clilog"
	"io"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
)

// Appdevelopers holds a single developer
type Appdeveloper struct {
	EMail       string      `json:"email,omitempty"`
	FirstName   string      `json:"firstName,omitempty"`
	LastName    string      `json:"lastName,omitempty"`
	Attributes  []Attribute `json:"attributes,omitempty"`
	Apps        []string    `json:"apps,omitempty"`
	Companies   []string    `json:"companies,omitempty"`
	Username    string      `json:"userName,omitempty"`
	DeveloperId string      `json:"developerId,omitempty"`
	Status      *string     `json:"status,omitempty"`
	AccessType  string      `json:"accessType,omitempty"`
	AppFamily   string      `json:"appFamily,omitempty"`
}

// Appdevelopers hold an array of developers
type Appdevelopers struct {
	Developer []Appdeveloper `json:"developer,omitempty"`
}

// Attribute to used to hold custom attributes for entities
type Attribute struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

// createDeveloperRequest is the payload for creating a developer. Fields are
// always emitted (no omitempty) to match the API's expected request shape.
type createDeveloperRequest struct {
	EMail      string                     `json:"email"`
	FirstName  string                     `json:"firstName"`
	LastName   string                     `json:"lastName"`
	Username   string                     `json:"userName"`
	Attributes []createDeveloperAttribute `json:"attributes,omitempty"`
}

type createDeveloperAttribute struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Create
func Create(email string, firstName string, lastName string, username string, attrs map[string]string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())

	dev := createDeveloperRequest{
		EMail:     email,
		FirstName: firstName,
		LastName:  lastName,
		Username:  username,
	}
	for key, value := range attrs {
		dev.Attributes = append(dev.Attributes, createDeveloperAttribute{Name: key, Value: value})
	}

	payloadBytes, err := json.Marshal(dev)
	if err != nil {
		return nil, err
	}
	payload := string(payloadBytes)
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers")
	respBody, err = apiclient.HttpClient(u.String(), payload)
	return respBody, err
}

// Delete
func Delete(email string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", url.QueryEscape(email)) // since developer emails can have +
	respBody, err = apiclient.HttpClient(u.String(), "", "DELETE")
	return respBody, err
}

// Get
func Get(email string) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", url.QueryEscape(email)) // since developer emails can have +
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// Update
func Update(email string, firstName string, lastName string, username string, status string, attrs map[string]string) (respBody []byte, err error) {
	apiclient.ClientPrintHttpResponse.Set(false)
	devattrs := []Attribute{}

	devRespBody, err := Get(email)
	if err != nil {
		return nil, err
	}
	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())

	d := Appdeveloper{}
	if err = json.Unmarshal(devRespBody, &d); err != nil {
		return nil, err
	}

	if firstName != "" {
		d.FirstName = firstName
	}

	if lastName != "" {
		d.LastName = lastName
	}

	if username != "" {
		d.Username = username
	}

	if len(attrs) > 0 {
		for k, v := range attrs {
			a := Attribute{}
			a.Name = k
			a.Value = v
			devattrs = append(devattrs, a)
		}
		d.Attributes = devattrs
	}

	if status != "" {
		apiclient.ClientPrintHttpResponse.Set(false)
		err = setDeveloperStatus(email, status)
		apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
		if err != nil {
			return nil, err
		}
	}

	reqBody, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", url.QueryEscape(email))
	respBody, err = apiclient.HttpClient(u.String(), string(reqBody), "PUT")
	return respBody, err
}

func setDeveloperStatus(email string, action string) (err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", url.QueryEscape(email))
	q := u.Query()
	q.Set("action", action)
	u.RawQuery = q.Encode()

	_, err = apiclient.HttpClient(u.String(), "", "POST", "application/octet-stream")
	return err
}

// GetDeveloperId
func GetDeveloperId(email string) (developerId string, err error) {
	apiclient.ClientPrintHttpResponse.Set(false)
	defer apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
	var developerMap map[string]interface{}
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", url.QueryEscape(email)) // since developer emails can have +
	respBody, err := apiclient.HttpClient(u.String())
	if err != nil {
		return "", err
	}

	err = json.Unmarshal(respBody, &developerMap)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%v", developerMap["developerId"]), nil
}

// GetApps
func GetApps(name string, expand bool) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	if expand {
		u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", name, "apps")
		q := u.Query()
		q.Set("expand", "true")
		u.RawQuery = q.Encode()
	} else {
		u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers", name, "apps")
	}
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// List
func List(count int, expand bool, ids string, startKey string,
	app string, includeCompany bool,
) (respBody []byte, err error) {
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers")
	q := u.Query()
	if expand {
		q.Set("expand", "true")
	} else {
		q.Set("expand", "false")
	}
	if count != -1 {
		q.Set("count", strconv.Itoa(count))
	}
	if ids != "" {
		q.Set("ids", ids)
	}
	if includeCompany {
		q.Set("includeCompany", "true")
	}
	if startKey != "" {
		q.Set("startKey", startKey)
	}

	u.RawQuery = q.Encode()
	respBody, err = apiclient.HttpClient(u.String())
	return respBody, err
}

// Export
func Export() (respBody []byte, err error) {
	// don't print to sysout
	apiclient.ClientPrintHttpResponse.Set(false)
	devs := Appdevelopers{}
	startKey := ""
	for {
		d := Appdevelopers{}
		respBody, err := List(-1, true, "", startKey, "", false)
		if err != nil {
			return nil, err
		}
		err = json.Unmarshal(respBody, &d)
		if err != nil {
			return nil, err
		}
		//Fix for #694
		if len(d.Developer) == 1 && startKey == "" {
			devs.Developer = append(devs.Developer, d.Developer...)
			break
		} else if len(d.Developer) > 1 {
			devs.Developer = append(devs.Developer, d.Developer...)
			startKey = devs.Developer[len(devs.Developer)-1].EMail
		} else {
			break
		}
	}

	apiclient.ClientPrintHttpResponse.Set(apiclient.GetCmdPrintHttpResponseSetting())
	respBody, err = json.Marshal(&devs)
	if err != nil {
		return nil, err
	}
	respBody, err = apiclient.PrettifyJSON(respBody)
	return respBody, err
}

// Import
func Import(conn int, filePath string) error {
	entities, err := ReadDevelopersFile(filePath)
	if err != nil {
		clilog.Error.Println("Error reading file: ", err)
		return err
	}

	numEntities := len(entities.Developer)
	clilog.Debug.Printf("Found %d developers in the file\n", numEntities)
	clilog.Debug.Printf("Create developers with %d connections\n", conn)

	jobChan := make(chan Appdeveloper)
	errChan := make(chan error)

	fanOutWg := sync.WaitGroup{}
	fanInWg := sync.WaitGroup{}

	errs := []string{}
	fanInWg.Add(1)
	go func() {
		defer fanInWg.Done()
		for {
			newErr, ok := <-errChan
			if !ok {
				return
			}
			errs = append(errs, newErr.Error())
		}
	}()

	for i := 0; i < conn; i++ {
		fanOutWg.Add(1)
		go createAsyncDeveloper(&fanOutWg, jobChan, errChan)
	}

	for _, entity := range entities.Developer {
		jobChan <- entity
	}
	close(jobChan)
	fanOutWg.Wait()
	close(errChan)
	fanInWg.Wait()

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}

func createAsyncDeveloper(wg *sync.WaitGroup, jobs <-chan Appdeveloper, errs chan<- error) {
	defer wg.Done()
	u, _ := url.Parse(apiclient.GetApigeeBaseURL())
	u.Path = path.Join(u.Path, apiclient.GetApigeeOrg(), "developers")

	for {
		job, ok := <-jobs
		if !ok {
			return
		}
		dev, err := json.Marshal(job)
		if err != nil {
			errs <- err
			continue
		}
		_, err = apiclient.HttpClient(u.String(), string(dev))
		if err != nil {
			errs <- err
			continue
		}
		clilog.Debug.Printf("Completed entity: %s", job.EMail)
	}
}

// ReadDevelopersFile
func ReadDevelopersFile(filePath string) (Appdevelopers, error) {
	devs := Appdevelopers{}

	jsonFile, err := os.Open(filePath)
	if err != nil {
		return devs, err
	}

	defer jsonFile.Close()

	byteValue, err := io.ReadAll(jsonFile)
	if err != nil {
		return devs, err
	}

	err = json.Unmarshal(byteValue, &devs)
	if err != nil {
		return devs, err
	}

	return devs, nil
}
