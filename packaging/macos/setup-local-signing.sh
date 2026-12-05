#!/usr/bin/env bash
set -euo pipefail

# Creates a reusable local code-signing identity in the login keychain.
# Keeping the same certificate across rebuilds gives macOS TCC a stable app
# identity, so Files & Folders and Full Disk Access grants survive updates.
#
# The private key never leaves the local keychain and is never written to the
# repository. Run this once per macOS login account.

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "This script is for macOS only." >&2
  exit 1
fi

IDENTITY="${SONAR_LOCAL_SIGN_IDENTITY:-Sonar Local Signing}"
KEYCHAIN="${HOME}/Library/Keychains/login.keychain-db"

if security find-identity -v -p codesigning 2>/dev/null | grep -Fq "\"${IDENTITY}\""; then
  echo "==> Code-signing identity already exists: ${IDENTITY}"
  exit 0
fi

for tool in openssl security; do
  if ! command -v "${tool}" >/dev/null 2>&1; then
    echo "Required tool not found: ${tool}" >&2
    exit 1
  fi
done

WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sonar-signing.XXXXXX")"
trap 'rm -rf "${WORK_DIR}"' EXIT
chmod 700 "${WORK_DIR}"

cat > "${WORK_DIR}/openssl.cnf" <<EOF
[req]
distinguished_name = dn
x509_extensions = extensions
prompt = no

[dn]
CN = ${IDENTITY}
O = Sonar Local Development

[extensions]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = codeSigning
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid,issuer
EOF

echo "==> Generating local code-signing certificate: ${IDENTITY}"
openssl req -new -newkey rsa:3072 -nodes -x509 -days 3650 \
  -keyout "${WORK_DIR}/key.pem" \
  -out "${WORK_DIR}/cert.pem" \
  -config "${WORK_DIR}/openssl.cnf" >/dev/null 2>&1

openssl pkcs12 -export \
  -inkey "${WORK_DIR}/key.pem" \
  -in "${WORK_DIR}/cert.pem" \
  -name "${IDENTITY}" \
  -out "${WORK_DIR}/identity.p12" \
  -passout pass:sonar-local >/dev/null 2>&1

echo "==> Importing the identity into the login keychain..."
security import "${WORK_DIR}/identity.p12" \
  -k "${KEYCHAIN}" \
  -P sonar-local \
  -T /usr/bin/codesign \
  -T /usr/bin/security >/dev/null

echo "==> Trusting the certificate for local code signing..."
security add-trusted-cert \
  -r trustRoot \
  -p codeSign \
  -k "${KEYCHAIN}" \
  "${WORK_DIR}/cert.pem"

if ! security find-identity -v -p codesigning 2>/dev/null | grep -Fq "\"${IDENTITY}\""; then
  echo "Failed to create a valid code-signing identity: ${IDENTITY}" >&2
  exit 1
fi

echo "==> Ready. Build with: ./packaging/macos/build-app.sh arm64 <version>"
echo "    The build script will automatically select \"${IDENTITY}\"."
