#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
python dev/preview/run.py
ls dev/preview/shots
