#!/usr/bin/env bash
set -euo pipefail

: "${IMAGE_TAG:?IMAGE_TAG is required}"
: "${ECR_REGISTRY:?ECR_REGISTRY is required}"
: "${ECR_REPOSITORY_PREFIX:?ECR_REPOSITORY_PREFIX is required}"
: "${AWS_REGION:?AWS_REGION is required}"
: "${AWS_DEPLOY_PATH:?AWS_DEPLOY_PATH is required}"

if [[ ! "$IMAGE_TAG" =~ ^[0-9a-f]{40}$ ]]; then
  echo "IMAGE_TAG must be a full lowercase Git commit SHA." >&2
  exit 1
fi

cd "$AWS_DEPLOY_PATH"

for command in aws curl docker git; do
  command -v "$command" >/dev/null || {
    echo "Required command is missing on the EC2 host: $command" >&2
    exit 1
  }
done

test -f .env
git -c safe.directory="$AWS_DEPLOY_PATH" -C "$AWS_DEPLOY_PATH" fetch origin main
if [[ "$(git -c safe.directory="$AWS_DEPLOY_PATH" -C "$AWS_DEPLOY_PATH" rev-parse origin/main)" != "$IMAGE_TAG" ]]; then
  echo "The deployed commit is no longer the current origin/main; refusing a stale deployment." >&2
  exit 1
fi
git -c safe.directory="$AWS_DEPLOY_PATH" -C "$AWS_DEPLOY_PATH" merge --ff-only "$IMAGE_TAG"

compose() {
  docker compose --profile observability -f compose.yaml -f compose.prod.yaml -f compose.aws.yaml "$@"
}

previous_tag="$(awk -F= '$1 == "IMAGE_TAG" { print $2 }' .env | tail -n 1)"
previous_tag="${previous_tag#\"}"
previous_tag="${previous_tag%\"}"

aws ecr get-login-password --region "$AWS_REGION" |
  docker login --username AWS --password-stdin "$ECR_REGISTRY"
compose config --quiet
compose pull db web weather-service nhl-service task-service library-service prometheus loki grafana otel-collector
compose up -d --wait db
compose run --rm --no-deps migrate

wait_for_health() {
  for _ in $(seq 1 24); do
    if curl --fail --silent --max-time 3 http://127.0.0.1:8080/healthz >/dev/null &&
      curl --fail --silent --max-time 3 http://127.0.0.1:8081/healthz >/dev/null &&
      curl --fail --silent --max-time 3 http://127.0.0.1:8082/healthz >/dev/null &&
      curl --fail --silent --max-time 3 http://127.0.0.1:8083/api/v1/reading-items/stats/summary >/dev/null &&
      compose exec -T web caddy validate --config /etc/caddy/Caddyfile.aws --adapter caddyfile >/dev/null 2>&1; then
      return 0
    fi
    sleep 5
  done
  return 1
}

write_image_tag() {
  local tag="$1"
  local temp_file

  temp_file="$(mktemp .env.XXXXXX)"
  awk -v tag="$tag" '
    BEGIN { updated = 0 }
    /^IMAGE_TAG=/ {
      if (!updated) {
        print "IMAGE_TAG=" tag
        updated = 1
      }
      next
    }
    { print }
    END {
      if (!updated) {
        print "IMAGE_TAG=" tag
      }
    }
  ' .env >"$temp_file"
  chmod --reference=.env "$temp_file"
  mv "$temp_file" .env
}

rollback() {
  if [[ "$previous_tag" =~ ^[0-9a-f]{40}$ ]]; then
    echo "Deployment health check failed; restoring ${previous_tag}." >&2
    export IMAGE_TAG="$previous_tag"
    if compose pull web weather-service nhl-service task-service &&
      compose up -d --no-build --pull never --no-deps web weather-service nhl-service task-service &&
      compose up -d --no-build --pull never --no-deps prometheus loki grafana otel-collector; then
      if ! compose pull library-service ||
        ! compose up -d --no-build --pull never --no-deps library-service; then
        echo "Previous Library image unavailable or failed to start; rollback is incomplete and requires manual recovery." >&2
        return 1
      fi
      if wait_for_health; then
        echo "Rollback to ${previous_tag} succeeded." >&2
      else
        echo "Rollback to ${previous_tag} failed health checks; manual recovery is required." >&2
      fi
    else
      echo "Rollback to ${previous_tag} failed; manual recovery is required." >&2
    fi
  else
    echo "Deployment health check failed and no previous SHA-tagged release is recorded; manual recovery is required." >&2
  fi
}

if ! compose up -d --no-build --pull never; then
  rollback
  exit 1
fi

if ! compose up -d --no-build --pull never --no-deps --force-recreate prometheus; then
  rollback
  exit 1
fi

if ! wait_for_health; then
  rollback
  exit 1
fi

write_image_tag "$IMAGE_TAG"
compose ps
echo "Deployment of ${IMAGE_TAG} succeeded."
