# This Dockerfile is for the cloudbuild-backend-scripts image.
# It will be used to host scripts for cloudbuild to run.
# See cloudbuild_backend_scripts.yaml for more detail.
FROM alpine
COPY /cb_scripts/* ./
