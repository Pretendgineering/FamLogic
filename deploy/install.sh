#!/bin/sh
# Installs or updates a FamLogic 1.0 TEST server with Docker, from the published image.
#
#   curl -fsSL https://raw.githubusercontent.com/Pretendgineering/FamLogic/main/deploy/install.sh | sh
#
# (Releases' "latest" link skips pre-releases, so it cannot be used while every release is one.)
# Run it again at any time to update: your data and keys live in Docker volumes and are kept.
# Settings: FAMLOGIC_DIR (default ~/famlogic), FAMLOGIC_HOST_PORT (default 8090),
# FAMLOGIC_IMAGE_TAG (default edge), FAMLOGIC_REPO_REF (default main).
set -eu

DIR="${FAMLOGIC_DIR:-$HOME/famlogic}"
REF="${FAMLOGIC_REPO_REF:-main}"
RAW="https://raw.githubusercontent.com/Pretendgineering/FamLogic/$REF/deploy/docker-compose.release.yml"

say() { printf '%s\n' "$*"; }
die() { printf 'Cannot continue: %s\n' "$*" >&2; exit 1; }

command -v docker >/dev/null 2>&1 || die "Docker is not installed. Install Docker Engine 24 or newer first: https://docs.docker.com/engine/install/"
docker compose version >/dev/null 2>&1 || die "The Docker Compose plugin is missing ('docker compose version' fails)."
command -v curl >/dev/null 2>&1 || die "curl is needed."

mkdir -p "$DIR"
cd "$DIR"
say "FamLogic test server folder: $DIR"

curl -fsSL "$RAW" -o docker-compose.yml.new || die "could not download the compose file from $RAW"
mv docker-compose.yml.new docker-compose.yml

fresh=no
if [ ! -f .env ]; then
  fresh=yes
  # 24 random letters and digits; the guard that stops others on your network claiming the server first.
  pw=$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 24 || true)
  [ "${#pw}" -ge 12 ] || die "could not make a setup password."
  umask 077
  {
    echo "FAMLOGIC_SETUP_PASSWORD=$pw"
    echo "FAMLOGIC_HOST_PORT=${FAMLOGIC_HOST_PORT:-8090}"
    echo "FAMLOGIC_IMAGE_TAG=${FAMLOGIC_IMAGE_TAG:-edge}"
  } > .env
fi
# shellcheck disable=SC1091
. ./.env
port="${FAMLOGIC_HOST_PORT:-8090}"

docker compose pull
docker compose up -d

say "Waiting for the server to be ready..."
i=0
until curl -fs "http://localhost:$port/readyz" >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -le 60 ] || { docker compose logs --tail 30 server; die "the server did not become ready in 2 minutes."; }
  sleep 2
done

say ""
say "FamLogic is running: http://<this computer's address>:$port"
if [ "$fresh" = yes ]; then
  say ""
  say "First-run setup password: $FAMLOGIC_SETUP_PASSWORD"
  say "(also saved in $DIR/.env, readable only by you). Open the page, enter it, and create the first account."
  say "Then save the recovery kit when the page asks. Without it a backup cannot be opened after a disk failure."
else
  say "Updated. Your data and keys were kept."
fi
say "This is a test build. Do not put real family data on it until the 1.0 release is approved."
