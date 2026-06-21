#!/usr/bin/env bash
set -euo pipefail

IMAGE="matteline/oncallscheduler:latest"
CURRENT_STEP="initializing"

fail() {
  local exit_code=$?
  echo
  echo "Deploy failed while ${CURRENT_STEP}."
  echo "Exit code: ${exit_code}"

  case "${CURRENT_STEP}" in
    "starting Docker")
      echo "Try running: sudo service docker start"
      ;;
    "checking Docker")
      echo "Docker did not respond. Try: sudo docker info"
      ;;
    "building the image")
      echo "The Docker build failed. Check the Dockerfile and build output above."
      ;;
    "pushing the image")
      echo "The Docker push failed. Try: sudo docker login"
      ;;
  esac

  exit "${exit_code}"
}

trap fail ERR

run_step() {
  CURRENT_STEP="$1"
  shift
  echo
  echo "==> ${CURRENT_STEP}"
  "$@"
}

run_step "starting Docker" sudo service docker start

run_step "checking Docker" sudo docker info

run_step "building the image" sudo docker build -t "${IMAGE}" .

run_step "pushing the image" sudo docker push "${IMAGE}"

echo
echo "Done. Pushed ${IMAGE}."
