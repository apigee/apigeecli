# Copyright 2024 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

FROM gcr.io/projectsigstore/cosign:v2.6.1@sha256:68839b7f13dac5a6744a5d8818e984dd39183374e37855c19e14d623d9bc9037 AS cosign

FROM mcr.microsoft.com/devcontainers/go:1.25-bookworm@sha256:21419f065da72c4f6b8eac9d4ebf2cbc7487606d7cc01ee2bfa3070166685389

COPY --from=cosign /ko-app/cosign /usr/bin

#v1.1.1
RUN go install github.com/google/addlicense@dc31ac9ffcca99c9457226366135701794b128c0

# v1.6.0
RUN go install github.com/google/go-licenses@5348b744d0983d85713295ea08a20cca1654a45e

# v0.7.0
RUN go install mvdan.cc/gofumpt@86bffd62437a3c437c0b84d5d5ab244824e762fc

RUN curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/25c5369a93aacb8cccea0d46e1569ca4a194564d/install.sh | sh -s -- -b $(go env GOPATH)/bin v2.15.0

# goreleaser v2.20.5; sha256 values from the release's checksums.txt
RUN arch="$(dpkg --print-architecture)" \
    && case "$arch" in \
         amd64) sha=28fbc82b85497da606d4267cc539303d9c7d3d07ad70c74edf9657f39d6ba813 ;; \
         arm64) sha=d2daf5e661634e4d675d1afc54e9888b4d0f96b9e0903d86bb583b029315b060 ;; \
         *) echo "unsupported architecture: $arch" >&2; exit 1 ;; \
       esac \
    && curl -sSfL -o /tmp/goreleaser.deb "https://github.com/goreleaser/goreleaser/releases/download/v2.20.5/goreleaser_2.20.5_${arch}.deb" \
    && echo "${sha}  /tmp/goreleaser.deb" | sha256sum -c - \
    && sudo apt-get update \
    && sudo apt-get install -y /tmp/goreleaser.deb curl jq \
    && rm /tmp/goreleaser.deb

# ref: https://stackoverflow.com/questions/28372328/how-to-install-the-google-cloud-sdk-in-a-docker-image
RUN curl https://dl.google.com/dl/cloudsdk/release/google-cloud-sdk.tar.gz > /tmp/google-cloud-sdk.tar.gz

RUN mkdir -p /usr/local/gcloud \
    && tar -C /usr/local/gcloud -xvf /tmp/google-cloud-sdk.tar.gz \
    && /usr/local/gcloud/google-cloud-sdk/install.sh

ENV PATH $PATH:/usr/local/gcloud/google-cloud-sdk/bin
