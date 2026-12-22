#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Download the vendor's OpenAPI specs at the commits vendor.yaml pins.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p specs
if [[ ! -s specs/gitlab.yaml ]]; then
  commit=35ad75ae9e9a16a5bebda796afdf0679ba6ace40
  # The web raw endpoint periodically rate-limits shared CI runners.
  api="https://gitlab.com/api/v4/projects/gitlab-org%2Fgitlab/repository/files/doc%2Fapi%2Fopenapi%2Fopenapi_v3.yaml/raw?ref=$commit"
  raw="https://gitlab.com/gitlab-org/gitlab/-/raw/$commit/doc/api/openapi/openapi_v3.yaml"
  curl -fsSL --max-time 90 -o specs/gitlab.yaml.part "$api" ||
    curl -fsSL --retry 2 --retry-max-time 30 --max-time 90 -o specs/gitlab.yaml.part "$raw"
  mv specs/gitlab.yaml.part specs/gitlab.yaml
fi
