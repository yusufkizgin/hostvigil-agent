#!/bin/sh
# Builds a repository with a throwaway key from dist/ and lets apt verify it.
# Needs root and apt. Leaves the system's apt configuration untouched.
set -eu

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 755 "$work"

export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
gpg --batch --passphrase '' --quick-gen-key 'throwaway test key' ed25519 sign never

sh scripts/build-apt-repo.sh dist "$work/repo"

echo "deb [signed-by=$work/repo/key.gpg] file:$work/repo stable main" > "$work/sources.list"
mkdir -p "$work/lists/partial"
apt() {
  apt-get \
    -o Dir::Etc::SourceList="$work/sources.list" \
    -o Dir::Etc::SourceParts=- \
    -o Dir::State::Lists="$work/lists" \
    -o Dir::Cache::pkgcache= \
    -o Dir::Cache::srcpkgcache= \
    -o APT::Sandbox::User=root \
    -o APT::Update::Error-Mode=any \
    "$@"
}
apt update
(cd "$work" && apt download hostvigil-agent)
ls "$work"/hostvigil-agent_*.deb
echo "apt repository ok"
