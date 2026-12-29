#!/bin/sh
set -eu

image="docker.io/library/alpine@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2"
rootfs="${XDG_DATA_HOME:-$HOME/.local/share}/leto/rootfs"

if [ -e "$rootfs" ]; then
	echo "$rootfs already exists" >&2
	exit 1
fi

partial="$rootfs.partial"
mkdir -p "$partial"
container=$(podman create "$image" true)
trap 'podman rm "$container" >/dev/null' EXIT
podman export "$container" | tar -x -C "$partial" --exclude='dev/*'
mv "$partial" "$rootfs"
echo "$rootfs"
