#!/bin/bash -e

python3 -m venv venv
venv/bin/pip3 install "google-cloud-aiplatform>=1.38" "notebook"

echo "source venv/bin/activate"

