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
threads=${OSRM_THREADS:-1}
case "$threads" in
  0*|*[!0-9]*) echo "OSRM_THREADS должно быть положительным целым числом" >&2; exit 1 ;;
esac
cache="$PWD/data/RU-VLA.osm.pbf"
check_pbf() {
  if ! head -c 128 "$1" | LC_ALL=C grep -aq 'OSMHeader'; then
    echo "Нет заголовка OSM PBF в $1. Для обновления задайте OSRM_REFRESH=1." >&2
    exit 1
  fi
}
if [ -n "${OSRM_PBF_FILE:-}" ]; then
  source_file=$OSRM_PBF_FILE
else
  if [ ! -s "$cache" ] || [ "${OSRM_REFRESH:-0}" = 1 ]; then
    curl --fail --show-error --location --proto '=https' --proto-redir '=https' \
      --retry 3 --connect-timeout 20 --max-time 1800 \
      --output "$stage/download.pbf" https://www.osmlab.ru/regions/RU-VLA.pbf
    check_pbf "$stage/download.pbf"
    mv "$stage/download.pbf" "$cache"
  fi
  source_file=$cache
fi
check_pbf "$source_file"
echo "Источник: $source_file. Потоков OSRM: $threads."
run_step() {
  step=$1
  shift
  "$@" || {
    rc=$?
    if [ "$rc" = 137 ]; then
      echo "$step: SIGKILL (137). Проверьте нехватку памяти и лимит Docker." >&2
      echo "Источник сохранён: $source_file. Повторите make osrm-vladimir после освобождения памяти." >&2
      echo "События OOM: docker events --since 15m --until $(date +%s) --filter event=oom" >&2
    fi
    exit "$rc"
  }
}
cp "$source_file" "$stage/source.osm.pbf"
user="$(id -u):$(id -g)"
case "${OSRM_FILTER:-1}" in
  1)
    # Osmium включает узлы выбранных дорог и участников отношений автоматически.
    run_step build docker build -t tsfera-osmium:bookworm docker/osmium
    run_step osmium docker run --rm --network none --user "$user" -e OSMIUM_POOL_THREADS=1 \
      -v "$stage:/data" tsfera-osmium:bookworm tags-filter /data/source.osm.pbf \
      w/highway w/route=ferry,shuttle_train w/railway=platform w/public_transport=platform \
      'r/type=restriction*' r/route=road,ferry,shuttle_train r/type=connectivity \
      -o /data/region.osm.pbf
    check_pbf "$stage/region.osm.pbf"
    rm "$stage/source.osm.pbf"
    ;;
  0) mv "$stage/source.osm.pbf" "$stage/region.osm.pbf" ;;
  *) echo "OSRM_FILTER принимает 0 или 1" >&2; exit 1 ;;
esac
prepare() {
  tool=$1
  shift
  run_step "$tool" env OSRM_DATA_DIR="$stage" docker compose --profile routing run --rm -T --no-deps \
    --user "$user" -e OSMIUM_POOL_THREADS="$threads" osrm "$tool" --threads "$threads" "$@"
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
