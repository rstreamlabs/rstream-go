#!/usr/bin/env bash

set -euo pipefail

options=(
  -o Acquire::Retries=3
  -o Acquire::http::Timeout=30
  -o Acquire::https::Timeout=30
)
sudo timeout 5m apt-get "${options[@]}" -o APT::Update::Error-Mode=any update
sudo DEBIAN_FRONTEND=noninteractive timeout 10m apt-get "${options[@]}" install -y "$@"
