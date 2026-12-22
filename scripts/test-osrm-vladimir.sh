#!/bin/sh
# Проверка оркестрации без сети и Docker.
set -eu
testdir=$(mktemp -d)
trap 'rm -rf "$testdir"' EXIT
mkdir -p "$testdir/scripts" "$testdir/bin"
cp "$(dirname "$0")/osrm-vladimir.sh" "$testdir/scripts/"
cd "$testdir"
export PATH="$PWD/bin:$PATH"
unset OSRM_PBF_FILE OSRM_REFRESH OSRM_THREADS OSRM_FILTER
cat > bin/curl <<'MOCK'
#!/bin/sh
echo download >> downloads
while [ "$1" != --output ]; do shift; done
printf 'OSMHeader-test' > "$2"
MOCK
cat > bin/docker <<'MOCK'
#!/bin/sh
echo "$*" >> steps
case "$1" in
 build) exit 0 ;;
 run)
   while [ "$1" != -v ]; do shift; done
   dir=${2%:/data}
   cp "$dir/source.osm.pbf" "$dir/region.osm.pbf" ;;
 compose)
   case "$*" in
     *osrm-extract*) exit "${EXTRACT_STATUS:-0}" ;;
     *osrm-customize*)
       echo graph > "$OSRM_DATA_DIR/region.osrm.mldgr"
       echo metrics > "$OSRM_DATA_DIR/region.osrm.cell_metrics" ;;
   esac ;;
 *) exit 2 ;;
esac
MOCK
chmod +x bin/*
rc=0
EXTRACT_STATUS=137 sh scripts/osrm-vladimir.sh 2>err || rc=$?
test "$rc" = 137
grep -q SIGKILL err
test -s data/RU-VLA.osm.pbf
test ! -e data/osrm
test ! -e data/.osrm-prepare.lock
sh scripts/osrm-vladimir.sh
test "$(grep -c download downloads)" = 1
test "$(grep -c 'tags-filter' steps)" = 2
test "$(grep -c 'osrm-extract --threads 1' steps)" = 2
test -s data/osrm/region.osrm.mldgr
if sh scripts/osrm-vladimir.sh 2>/dev/null; then exit 1; fi
mv data/osrm data/backup
OSRM_FILTER=0 OSRM_THREADS=2 OSRM_REFRESH=1 sh scripts/osrm-vladimir.sh
test "$(grep -c download downloads)" = 2
test "$(grep -c 'tags-filter' steps)" = 2
grep -q 'osrm-extract --threads 2' steps
