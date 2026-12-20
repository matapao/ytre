#!/bin/bash
# In the container of the Dockerfile: builds the image from /src, and writes to /out, as $1, what goes on a card.
set -euo pipefail
name=$1
sudo mkdir -p /work/out && sudo chown builder /work /work/out
cp -r /src /work/src
cd /opt/rpi-image-gen
./rpi-image-gen build -S /work/src -c /work/src/config.yaml -B /work/out >/work/build.log 2>&1 || {
	grep -v '^\s*$' /work/build.log | tail -60 >&2
	exit 1
}
image=$(echo /work/out/image-*/) deploy=$(echo /work/out/deploy-*/)
card="${image}raspberrypi.img"
# The file ends where the system does. The places after it are in the table, and filled on the Pi.
from=$(/usr/sbin/sfdisk -J "$card" | python3 -Ic 'import json, sys; print(json.load(sys.stdin)["partitiontable"]["partitions"][1]["start"])')
size=$(stat -c %s "${image}system.erofs")
truncate -s $((from * 512 + size)) "$card"
cmp -s "${image}system.erofs" <(tail -c "$size" "$card") || { echo "The system isn't on the card" >&2; exit 1; }
truncate -s %4M "$card"
xz -T0 -6 --stdout "$card" | sudo tee "/out/$name.img.xz" >/dev/null
{ sha256sum <"$card" | cut -d' ' -f1; stat -c %s "$card"; } | sudo tee "/out/$name.img.txt"
sudo cp "$deploy"/*.sbom "/out/$name.sbom.json"
sudo cp "$deploy/manifest" "/out/$name.packages.txt"
