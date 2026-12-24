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

Signs the checksums of <tag> if your own build, Hetzner, Vultr and GitHub Actions built the same files.

<own build> is the output directory of reproduce.sh. The files to upload and the end of the
release notes are written to the output directory (default: dist/release/<tag>).
EOT
	exit 2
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
for tool in curl gh git gpg jq unzip; do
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
for remote in "$forge.git" "https://github.com/$mirror.git"; do
	published=$(git ls-remote "$remote" "refs/tags/$tag" | cut -f1)
	[ "$published" = "$object" ] || fail "$remote has ${published:-no tag} instead of $object"
done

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
(cd "$files" && sha256 --check --strict SHA256SUMS) || fail "the files in $own don't match their checksums"
built_from_tag "$files/buildinfo.txt" || fail "$own was not built from $tag at $commit"

runs=$(curl -fsS "$rebuilds/runs?limit=30" | jq -r --arg tag "$tag" '
	[.workflow_runs[]
		| select(.workflow_id == "reproduce.yml" and .prettyref == "main")
		| select((.event_payload | fromjson? | .inputs.tag) == $tag)]
	| sort_by(-.id)[] | "\(.id) \(.html_url)"') || fail "can't list the runs of forkejo-builds/rebuild"
job_urls=()
for provider in hetzner vultr; do
	job_url=
	while read -r id run_url; do
		[ -n "$id" ] || break
		job_url=$(curl -fsS "$rebuilds/runs/$id/jobs" | jq -r --arg name "build ($provider)" \
			'[.[] | select(.name == $name and .status == "success")] | max_by(.attempt) | .html_url // empty') ||
			fail "can't list the jobs of $run_url"
		[ -z "$job_url" ] || break
	done <<<"$runs"
	[ -n "$job_url" ] || fail "forkejo-builds/rebuild has no finished build of $tag at $provider"
	job_urls+=("$job_url")
	curl -fsSL -o "$work/$provider.zip" "${job_url%/jobs/*}/artifacts/rebuild-$provider" || fail "can't download the result of $job_url"
	unzip -p "$work/$provider.zip" SHA256SUMS > "$work/$provider.sums"
	unzip -p "$work/$provider.zip" build/buildinfo.txt > "$work/$provider.txt"
	built_from_tag "$work/$provider.txt" || fail "$provider built another commit than $commit"
	diff "$files/SHA256SUMS" "$work/$provider.sums" || fail "$provider built other files"
done

pids=()
while read -r file; do
	gh attestation verify "$files/$file" --repo "$mirror" --format json \
		--signer-workflow "$mirror/.github/workflows/reproduce.yml" --deny-self-hosted-runners \
		--source-ref "refs/tags/$tag" --source-digest "$commit" > "$work/$file.json" &
	pids+=($!)
done < "$work/files"
for pid in "${pids[@]}"; do
	wait "$pid" || fail "GitHub Actions has not attested all files of $tag"
done
digest=$(sed -n "s/  forgejo-$version-linux-amd64\$//p" "$files/SHA256SUMS")
attestation=$(gh api "repos/$mirror/attestations/sha256:$digest" | jq --slurpfile verified "$work/forgejo-$version-linux-amd64.json" '
	[$verified[0][].verificationResult.signature.certificate.runInvocationURI] as $runs
	| [.attestations[]
		| {id: (.bundle_url | capture("/(?<id>[0-9]+)[.]json").id),
			run: (.bundle.dsseEnvelope.payload | @base64d | fromjson | .predicate.runDetails.metadata.invocationId)}
		| select(.run | IN($runs[]))][0] // empty')
[ -n "$attestation" ] || fail "can't find the number of GitHub's attestation"
attestation_url=https://github.com/$mirror/attestations/$(jq -r .id <<<"$attestation")
github_url=$(jq -r '.run | sub("/attempts/[0-9]+$"; "")' <<<"$attestation")

upload=$work/upload
mkdir "$upload"
cp "$files/SHA256SUMS" "$upload/"
mv "$files"/*.xz "$upload/"
cp "$files/buildinfo.txt" "$upload/buildinfo-own.txt"
cp "$work/hetzner.txt" "$upload/buildinfo-hetzner.txt"

echo "your build, Hetzner, Vultr and GitHub Actions built the same files, signing SHA256SUMS" >&2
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

> All builds were independently [reproduced]($forge/src/branch/main/.forkejo/RELEASES.md#reproducible-builds) by: [Hetzner](${job_urls[0]}), [Vultr](${job_urls[1]}), [GitHub Actions]($github_url) ([provenance attestation]($attestation_url)).
EOT
echo "upload the files in $out/upload and end the release notes with $out/notes.md" >&2
