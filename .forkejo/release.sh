#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

readonly key=E373BB0598A01DB268E6922E65C11E531BDD74DF
readonly forge=https://forkejo.org/forkejo/forkejo
readonly rebuilds=https://forkejo.org/api/v1/repos/forkejo-builds/rebuild/actions
readonly mirror=forkejo/forkejo

usage() {
	cat >&2 <<EOT
usage: $0 <tag> <own build> [output directory]

Signs the checksums of <tag> if your own build, Hetzner and Vultr built the same files.

<own build> is the output directory of reproduce.sh. The files to upload and the end of the
release notes are written to the output directory (default: dist/release/<tag>).
EOT
	exit 2
}

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

# Reads gpg's status lines. One signature has to be good and made with a key that belongs to the release key.
good_signature() {
	awk -v key="$key" '
		$1 != "[GNUPG:]" { next }
		$2 == "NEWSIG" { good = "" }
		$2 == "GOODSIG" { good = substr($3, length($3) - 15) }
		$2 == "VALIDSIG" && $NF == key && good != "" && good == substr($3, length($3) - 15) { found = 1 }
		END { exit !found }
	'
}

built_from_tag() {
	grep -qx "tag: $tag" "$1" && grep -qx "commit: $commit" "$1"
}

[ $# -ge 2 ] && [ $# -le 3 ] || usage
for tool in curl git gpg jq sha256sum unzip; do
	command -v "$tool" >/dev/null 2>&1 || fail "$tool is not installed"
done

tag=$1
own=$(cd "$2" && pwd)
version=${tag#v}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
out=${3:-$repo/dist/release/$tag}
if [ -e "$out" ] && [ -n "$(ls -A "$out")" ]; then
	fail "$out is not empty"
fi

work=$(mktemp -d)
cleanup() {
	GNUPGHOME=$work/gnupg gpgconf --kill all >/dev/null 2>&1 || true
	rm -rf "${work:?}"
}
trap cleanup EXIT
mkdir -m 700 "$work/gnupg"
GNUPGHOME=$work/gnupg gpg --batch --quiet --import "$here/KEYS"

git check-ref-format "refs/tags/$tag" || fail "$tag is not a valid tag name"
object=$(git -C "$repo" rev-parse --verify --quiet "refs/tags/$tag") || fail "there is no tag $tag here"
commit=$(git -C "$repo" rev-parse "refs/tags/$tag^{commit}")
[ "$(git -C "$repo" for-each-ref --format='%(tag)' "refs/tags/$tag")" = "$tag" ] || fail "the tag object of $tag has another name"
GNUPGHOME=$work/gnupg git -C "$repo" verify-tag --raw "refs/tags/$tag" 2>&1 | good_signature || fail "$tag has no good signature of the release key"
published=$(git ls-remote "$forge.git" "refs/tags/$tag" | cut -f1)
[ "$published" = "$object" ] || fail "$forge has ${published:-no tag} instead of $object"

for platform in amd64 arm-6 arm64; do
	printf '%s\n' "forgejo-$version-linux-$platform" "forgejo-$version-linux-$platform.xz"
done > "$work/files"
# Everything is checked, signed and published from this copy, so later changes to the own build have no effect.
files=$work/own
mkdir "$files"
cp "$own/SHA256SUMS" "$own/build/buildinfo.txt" "$files/"
cut -d' ' -f3 "$files/SHA256SUMS" | diff "$work/files" - || fail "$own/SHA256SUMS doesn't list the six files of $tag"
while read -r file; do
	cp "$own/$file" "$files/"
done < "$work/files"
(cd "$files" && sha256sum --check --strict SHA256SUMS) || fail "the files in $own don't match their checksums"
built_from_tag "$files/buildinfo.txt" || fail "$own was not built from $tag at $commit"

runs=$(curl -fsS "$rebuilds/runs?limit=30" | jq -r --arg tag "$tag" '
	[.workflow_runs[]
		| select(.workflow_id == "reproduce.yml" and .prettyref == "main")
		| select((.event_payload | fromjson? | .inputs.tag) == $tag)]
	| sort_by(-.id)[] | "\(.id) \(.html_url)"') || fail "can't list the runs of forkejo-builds/rebuild"
job_urls=()
for provider in hetzner vultr; do
	job=
	while read -r id run_url; do
		[ -n "$id" ] || break
		job=$(curl -fsS "$rebuilds/runs/$id/jobs" | jq -r --arg name "build ($provider)" \
			'[.[] | select(.name == $name and .status == "success")] | max_by(.attempt) // empty | "\(.id) \(.html_url)"') ||
			fail "can't list the jobs of $run_url"
		[ -z "$job" ] || break
	done <<<"$runs"
	[ -n "$job" ] || fail "forkejo-builds/rebuild has no finished build of $tag at $provider"
	job_url=${job#* }
	job_urls+=("$job_url")
	# Any job of a run can overwrite an artifact, but only the machine that ran a job can write its log.
	curl -fsSL -o "$work/$provider.log" "$rebuilds/jobs/${job%% *}/logs" || fail "can't download the log of $job_url"
	sed -nE 's/^[^ ]+ ([0-9a-f]{64}  forgejo-[^ ]+)$/\1/p' "$work/$provider.log" > "$work/$provider.sums"
	diff "$files/SHA256SUMS" "$work/$provider.sums" || fail "$provider built other files"
	curl -fsSL -o "$work/$provider.zip" "${job_url%/jobs/*}/artifacts/rebuild-$provider" || fail "can't download the result of $job_url"
	unzip -p "$work/$provider.zip" build/buildinfo.txt > "$work/$provider.txt"
	built_from_tag "$work/$provider.txt" || fail "$provider built another commit than $commit"
done

# GitHub builds and attests every release tag on its own. Its result is shown, but signing never depends on it.
# Prints the HTTP status, the answer is in github.json.
github() {
	curl -s --max-time 20 -o "$work/github.json" -w '%{http_code}' "https://api.github.com/repos/$mirror/$1" || true
}
attested=0 missing=0 attestation=''
while read -r digest _; do
	case $(github "attestations/sha256:$digest") in
		200)
			jq -e '.attestations | length > 0' "$work/github.json" >/dev/null 2>&1 || continue
			attested=$((attested + 1))
			attestation=$(jq -r '[.attestations[].bundle_url // "" | capture("/(?<id>[0-9]+)[.]json").id | tonumber] | max // empty' "$work/github.json" 2>/dev/null) || attestation=''
			;;
		404) missing=$((missing + 1)) ;;
	esac
done < "$files/SHA256SUMS"
run='' result=''
if [ "$(github "actions/workflows/reproduce.yml/runs?event=push&head_sha=$commit")" = 200 ]; then
	run=$(jq -r --arg tag "$tag" '[.workflow_runs[] | select(.head_branch == $tag)] | max_by(.id) | .id // empty' "$work/github.json" 2>/dev/null) || run=''
fi
if [ -n "$run" ] && [ "$(github "actions/runs/$run/jobs")" = 200 ]; then
	# The compare job waits until the release is published
	result=$(jq -r '[.jobs[] | select(.name != "compare")]
		| if any(.conclusion != null and .conclusion != "success") then "failure" else (.[] | select(.name == "attest") | .conclusion // empty) end' "$work/github.json" 2>/dev/null) || result=''
fi
run_url=https://github.com/$mirror/actions/runs/$run
github_note=". [GitHub Actions](https://github.com/$mirror/actions/workflows/reproduce.yml?query=branch%3A$tag) also rebuilds every release on its own, its run shows the result."
if [ "$attested" = 6 ]; then
	echo "GitHub Actions attested the same files" >&2
	[ -z "$run" ] || github_note=", [GitHub Actions]($run_url)${attestation:+ ([provenance attestation](https://github.com/$mirror/attestations/$attestation))}."
elif [ "$result" = success ] && [ "$missing" -gt 0 ]; then
	echo "WARNING: GitHub Actions built other files, compare them before you publish: $run_url" >&2
elif [ "$result" = failure ]; then
	echo "WARNING: GitHub's build failed: $run_url" >&2
else
	echo "found no result of GitHub Actions (still building, not started or not reachable), signing doesn't need it" >&2
fi

upload=$work/upload
mkdir "$upload"
cp "$files/SHA256SUMS" "$upload/"
mv "$files"/*.xz "$upload/"
cp "$files/buildinfo.txt" "$upload/buildinfo-own.txt"
cp "$work/hetzner.txt" "$upload/buildinfo-hetzner.txt"

echo "your build, Hetzner and Vultr built the same files, signing SHA256SUMS" >&2
gpg --local-user "$key" --armor --detach-sign --output "$upload/SHA256SUMS.asc" "$upload/SHA256SUMS" || fail "nothing was signed, run the same command again"
GNUPGHOME=$work/gnupg gpg --batch --status-fd 1 --verify "$upload/SHA256SUMS.asc" "$upload/SHA256SUMS" 2>/dev/null |
	good_signature || fail "the new signature is not a good signature of the release key"
mkdir -p "$out"
out=$(cd "$out" && pwd)
mv "$upload" "$out/"

cat > "$out/notes.md" <<EOT
---

<details>
<summary>PGP signature</summary>

The release key is \`E373 BB05 98A0 1DB2 68E6  922E 65C1 1E53 1BDD 74DF\` (\`Forkejo Releases <releases@forkejo.org>\`), in \`.forkejo/KEYS\`, on keys.openpgp.org and by WKD.

\`\`\`sh
gpg --locate-keys releases@forkejo.org
gpg --verify SHA256SUMS.asc SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
\`\`\`

</details>

> All builds were independently [reproduced]($forge/src/branch/main/.forkejo/RELEASES.md#reproducible-builds) by: [Hetzner](${job_urls[0]}), [Vultr](${job_urls[1]})$github_note
EOT
echo "upload the files in $out/upload and end the release notes with $out/notes.md" >&2
