#!/bin/sh
# Карта Владимирской области. Данные © OpenStreetMap contributors, ODbL.
set -eu
cd "$(dirname "$0")/.."
mkdir -p data
target="$PWD/data/osrm"
lock="$PWD/data/.osrm-prepare.lock"
mkdir "$lock" || { echo "Подготовка карты уже выполняется. Проверьте $lock" >&2; exit 1; }
stage=
cleanup() {
  if [ -n "$stage" ]; then rm -rf "$stage"; fi
  rmdir "$lock"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
if [ -e "$target" ] || [ -L "$target" ]; then
  echo "Каталог $target уже существует. Перенесите его в резервную копию при остановленном OSRM." >&2
  exit 1
fi
stage=$(mktemp -d "$PWD/data/.osrm-vladimir.XXXXXXXX")
file="$stage/region.osm.pbf"
if [ -n "${OSRM_PBF_FILE:-}" ]; then
  cp "$OSRM_PBF_FILE" "$file"
else
  curl --fail --show-error --location --proto '=https' --proto-redir '=https' \
    --retry 3 --connect-timeout 20 --max-time 1800 \
    --output "$file" https://www.osmlab.ru/regions/RU-VLA.pbf
fi
if ! head -c 128 "$file" | LC_ALL=C grep -aq 'OSMHeader'; then
  echo "Получен файл без заголовка OSM PBF" >&2
  exit 1
fi
prepare() {
  OSRM_DATA_DIR="$stage" docker compose --profile routing run --rm -T --no-deps \
    --user "$(id -u):$(id -g)" osrm "$@"
}
prepare osrm-extract -p /opt/car.lua /data/region.osm.pbf
prepare osrm-partition /data/region.osrm
prepare osrm-customize /data/region.osrm
test -s "$stage/region.osrm.mldgr"
test -s "$stage/region.osrm.cell_metrics"
chmod 755 "$stage"
mv "$stage" "$target"
stage=
echo "Карта RU-VLA готова. Запустите docker compose --profile routing up -d --force-recreate osrm"
