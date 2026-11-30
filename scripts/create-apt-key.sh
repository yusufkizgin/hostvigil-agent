#!/bin/sh
# Run once by the repository owner, on their own computer.
# Creates the apt signing key (kept in ~/.hostvigil-apt-key) and stores it as the
# APT_SIGNING_KEY secret of the GitHub repository. The key is never printed.
set -eu

repo=yusufkizgin/hostvigil-agent
export GNUPGHOME="$HOME/.hostvigil-apt-key"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME"

if [ -z "$(gpg --batch --list-secret-keys --with-colons)" ]; then
  gpg --batch --passphrase '' --quick-gen-key 'hostvigil-agent apt repository' ed25519 sign never
fi

gpg --batch --armor --export-secret-keys | gh secret set APT_SIGNING_KEY --repo "$repo"

echo
echo "Done. Back up the folder $GNUPGHOME somewhere safe."
