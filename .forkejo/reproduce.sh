#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

usage() {
	cat >&2 <<EOF
usage: $0 <tag> [platform...]

Rebuilds the release binaries of <tag> in pinned containers.

Platforms: linux/amd64 linux/arm64 linux/arm/v6 (default: all)
Environment:
	REPO       repository to fetch the tag from (default: this repository)
	CONTAINER  podman or docker (default: the one that is installed)
	OUT        output directory (default: dist/reproduce/<tag>)
	GOPROXY    Go module proxy for the build (default: the Dockerfile's)
EOF
	exit 2
}

log() {
	printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*" >&2
}

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$@"
	else
		shasum -a 256 "$@"
	fi
}

asset_suffix() {
	case $1 in
		linux/amd64) echo linux-amd64 ;;
		linux/arm64) echo linux-arm64 ;;
		linux/arm/v6) echo linux-arm-6 ;;
		*) return 1 ;;
	esac
}

fail_with_log() {
	tail -n 30 "$buildlog" >&2
	fail "$1, see $buildlog"
}

# data.forgejo.org mirrors these Docker Hub images and deletes versions that have been replaced.
original_repository() {
	case $1 in
		data.forgejo.org/oci/golang) echo docker.io/library/golang ;;
		data.forgejo.org/oci/xx) echo docker.io/tonistiigi/xx ;;
		*) return 1 ;;
	esac
}

[ $# -ge 1 ] || usage
tag=$1
shift
if [ $# -gt 0 ]; then
	platforms=("$@")
else
	platforms=(linux/amd64 linux/arm64 linux/arm/v6)
fi
for platform in "${platforms[@]}"; do
	asset_suffix "$platform" >/dev/null || fail "unsupported platform $platform"
done

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=${REPO:-$(git -C "$here" rev-parse --show-toplevel)}
if [ -d "$repo" ]; then
	repo=file://$(cd "$repo" && pwd)
fi

if [ -n "${CONTAINER:-}" ]; then
	engine=$CONTAINER
elif command -v podman >/dev/null 2>&1 && command -v docker >/dev/null 2>&1; then
	fail "both podman and docker are installed, set CONTAINER to choose one"
elif command -v podman >/dev/null 2>&1; then
	engine=podman
elif command -v docker >/dev/null 2>&1; then
	engine=docker
else
	fail "neither podman nor docker is installed"
fi
case $engine in
	podman | docker) ;;
	*) fail "CONTAINER must be podman or docker" ;;
esac

version=${tag#v}
out=${OUT:-$PWD/dist/reproduce/$tag}
if [ -e "$out" ] && [ -n "$(ls -A "$out")" ]; then
	fail "$out is not empty"
fi

work=$(mktemp -d)
images=()
container=
finished=
cleanup() {
	if [ -n "$container" ]; then
		"$engine" rm -f "$container" >/dev/null 2>&1 || true
	fi
	for image in ${images[@]+"${images[@]}"}; do
		"$engine" image rm -f "$image" >/dev/null 2>&1 || true
	done
	rm -rf "$work"
	if [ -z "$finished" ] && [ -d "$out/build" ]; then
		log "incomplete output and build logs are in $out, delete it before retrying"
	fi
}
trap cleanup EXIT

log "fetching $tag from $repo"
src=$work/src
git init -q --template= "$src"
git -C "$src" fetch -q --no-tags --depth=1 "$repo" "refs/tags/$tag:refs/tags/$tag"
git -C "$src" -c advice.detachedHead=false checkout -q --detach "refs/tags/$tag"
commit=$(git -C "$src" rev-parse HEAD)
described=$(git -C "$src" describe --exclude '*-test' --tags --always)
[ "$described" = "$tag" ] || fail "git describe gives $described instead of $tag"

lock=$src/.forkejo/reproduce.lock
lock_source="$tag:.forkejo/reproduce.lock"
if [ ! -f "$lock" ]; then
	lock=$here/reproduce.lock
	lock_source="reproduce.lock next to reproduce.sh"
fi

dockerfile=$work/Dockerfile
awk -v lock="$lock" '
	BEGIN {
		while ((getline line < lock) > 0) {
			split(line, field, " ")
			if (field[1] == "image") {
				pinned[field[2] ":" field[3]] = field[2] "@" field[4]
			}
		}
	}
	{ sub(/\r$/, "") }
	toupper($1) == "FROM" {
		for (i = 2; i <= NF; i++) {
			if ($i ~ /^--/) {
				continue
			}
			ref = $i
			if (ref !~ /:[^\/]*$/) {
				ref = ref ":latest"
			}
			if (ref in pinned) {
				$i = pinned[ref]
			}
			break
		}
	}
	{ print }
' "$src/Dockerfile" > "$dockerfile"

unpinned=$(awk -v target=build-env '
	function allowed(image) {
		return image == "scratch" || image ~ /^[0-9]+$/ || (tolower(image) in stage) || image ~ /@sha256:[0-9a-f]+$/
	}
	/^[ \t]*#/ {
		if (!started && tolower($0) ~ /^#[ \t]*syntax[ \t]*=/ && $0 !~ /@sha256:[0-9a-f]+/) {
			print
		}
		next
	}
	NF { started = 1 }
	toupper($1) == "FROM" {
		if (in_target) {
			exit
		}
		for (i = 2; i <= NF; i++) {
			if ($i !~ /^--/) {
				break
			}
		}
		if (!allowed($i)) {
			print
		}
		for (i = 2; i < NF; i++) {
			if (toupper($i) == "AS") {
				stage[tolower($(i + 1))] = 1
				in_target = tolower($(i + 1)) == target
			}
		}
		next
	}
	{
		for (i = 1; i <= NF; i++) {
			n = split($i, part, ",")
			for (j = 1; j <= n; j++) {
				value = ""
				if (part[j] ~ /^--(mount=)?from=/) {
					value = part[j]
					sub(/^--(mount=)?from=/, "", value)
				} else if (j > 1 && part[j] ~ /^from=/) {
					value = substr(part[j], 6)
				}
				if (value != "" && !allowed(value)) {
					print
				}
			}
		}
	}
' "$dockerfile")
[ -z "$unpinned" ] || fail "images missing from $lock_source: $unpinned"

pinned_images=$(awk '
	toupper($1) == "FROM" {
		for (i = 2; i <= NF; i++) {
			if ($i ~ /@sha256:[0-9a-f]+$/) {
				print $i
			}
		}
		if (tolower($NF) == "build-env") {
			exit
		}
	}
' "$dockerfile" | sort -u)
for pinned_image in $pinned_images; do
	"$engine" pull "$pinned_image" >/dev/null 2>&1 && continue
	original=$(original_repository "${pinned_image%@*}") || fail "can't pull $pinned_image"
	original=$original@${pinned_image#*@}
	log "can't pull $pinned_image, trying $original"
	"$engine" pull "$original" >/dev/null || fail "can't pull $original"
	sed "s|$pinned_image|$original|" "$dockerfile" > "$dockerfile.new"
	mv "$dockerfile.new" "$dockerfile"
done

gxz=$(sed -n 's/^GXZ_PACKAGE ?= \([^ ]*\).*/\1/p' "$src/Makefile")
[ -n "$gxz" ] || fail "GXZ_PACKAGE not found in the Makefile"

build_args=(--build-arg "RELEASE_VERSION=$version")
if [ -n "${GOPROXY:-}" ]; then
	build_args+=(--build-arg "GOPROXY=$GOPROXY")
fi
if [ "$engine" = docker ]; then
	build_args+=(--load)
else
	# Podman 4.3 sets BUILDPLATFORM to the target platform in FROM and allows only 1024 open files.
	build_args+=(
		--build-arg "BUILDPLATFORM=linux/$(podman info --format '{{.Host.Arch}}')"
		--ulimit nofile=65536:65536
	)
fi

mkdir -p "$out/build"
out=$(cd "$out" && pwd)
buildinfo=$out/build/buildinfo.txt
{
	echo "tag: $tag"
	echo "commit: $commit"
	echo "lock: $lock_source"
	echo "reproduce.sh: $(sha256 "$here/reproduce.sh" | cut -d' ' -f1)"
	echo "host: $(uname -sm)"
	echo "gxz: $gxz"
	echo
	"$engine" version
	if [ "$engine" = docker ]; then
		docker buildx version
	fi
	echo
	awk '{ sub(/\r$/, "") } toupper($1) == "FROM" { if (seen) exit; print; if (tolower($NF) == "build-env") seen = 1 }' "$dockerfile"
} > "$buildinfo"

log "using $engine, images pinned by $lock_source"
for platform in "${platforms[@]}"; do
	suffix=$(asset_suffix "$platform")
	asset=forgejo-$version-$suffix
	image=localhost/forkejo-reproduce-$$:$version-$suffix
	buildlog=$out/build/$asset.log
	images+=("$image")

	log "building $asset"
	"$engine" build --no-cache --platform "$platform" --target build-env "${build_args[@]}" \
		-f "$dockerfile" -t "$image" "$src" > "$buildlog" 2>&1 ||
		fail_with_log "building $asset failed"

	container=$("$engine" create "$image" 2>>"$buildlog")
	"$engine" cp "$container:/go/src/forgejo.org/gitea" "$out/$asset" 2>>"$buildlog"
	"$engine" rm "$container" >/dev/null
	container=
	if [ -L "$out/$asset" ] || [ ! -f "$out/$asset" ]; then
		fail "$asset is not a regular file"
	fi

	log "compressing $asset"
	"$engine" run --rm -i "$image" sh -c \
		"GOOS=\$(go env GOHOSTOS) GOARCH=\$(go env GOHOSTARCH) CGO_ENABLED=0 go run $gxz -9" \
		< "$out/$asset" > "$out/$asset.xz" 2>>"$buildlog" ||
		fail_with_log "compressing $asset failed"

	{
		echo
		echo "== $platform"
		"$engine" run --rm --network=none -e "TARGETPLATFORM=$platform" "$image" sh -c \
			'go version; echo "node $(node --version)"; echo "npm $(npm --version)"; echo; echo "build platform packages:"; apk info -v | LC_ALL=C sort; echo; echo "target platform packages:"; xx-apk info -v | LC_ALL=C sort' \
			2>>"$buildlog"
	} >> "$buildinfo" || fail_with_log "recording the toolchain of $asset failed"

	"$engine" image rm -f "$image" >/dev/null
done

log "writing checksums"
(
	cd "$out"
	for file in forgejo-*; do
		case $file in
			*.sha256) ;;
			*) sha256 "$file" > "$file.sha256" ;;
		esac
	done
	printf '%s\n' forgejo-*.sha256 | LC_ALL=C sort | while read -r file; do
		cat "$file"
	done > SHA256SUMS
)

finished=1
cat "$out/SHA256SUMS"
log "done: $out"
if [ "$engine" = podman ] && [ "$(uname -s)" = Darwin ]; then
	log "to return the VM's freed disk space to macOS: podman machine ssh sudo fstrim -av"
fi
