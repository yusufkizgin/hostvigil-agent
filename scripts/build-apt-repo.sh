#!/bin/sh
# Builds a signed apt repository from a directory of .deb files.
# The signing key must be the only secret key in the gpg keyring.
# Usage: build-apt-repo.sh <deb-dir> <output-dir>
set -eu

debs=$1
out=$2

mkdir -p "$out/pool/main"
cp "$debs"/*.deb "$out/pool/main/"
cd "$out"

for arch in amd64 arm64; do
  dir="dists/stable/main/binary-$arch"
  mkdir -p "$dir"
  apt-ftparchive --arch "$arch" packages pool/main > "$dir/Packages"
  gzip -9nk "$dir/Packages"
done

# Written outside dists/ first so the file does not list itself.
apt-ftparchive \
  -o APT::FTPArchive::Release::Origin=hostvigil-agent \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o APT::FTPArchive::Release::Components=main \
  -o "APT::FTPArchive::Release::Architectures=amd64 arm64" \
  release dists/stable > Release.tmp
mv Release.tmp dists/stable/Release

gpg --batch --yes --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --export -o key.gpg

cat > index.html <<'HTML'
<!doctype html>
<meta charset="utf-8">
<title>hostvigil-agent apt repository</title>
<p>apt repository of <a href="https://github.com/yusufkizgin/hostvigil-agent">hostvigil-agent</a>. Install instructions are in the README.</p>
HTML
