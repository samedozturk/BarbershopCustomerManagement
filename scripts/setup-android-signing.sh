#!/usr/bin/env bash
set +x
set -euo pipefail
umask 077

repo=github.com/samedozturk/BarbershopCustomerManagement
fingerprint_name=ANDROID_SIGNER_SHA256

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

for command in gh keytool base64 sha256sum flock; do
    command -v "$command" >/dev/null || fail "Eksik komut: $command. Fedora'da java-21-openjdk-devel ve gh paketlerini kur."
done

if ! gh auth status --hostname github.com >/dev/null 2>&1; then
    gh auth login --hostname github.com --web
fi
can_configure=$(gh api repos/samedozturk/BarbershopCustomerManagement --hostname github.com \
    --jq '.id == 1444274582 and .permissions.admin == true')
[[ "$can_configure" == true ]] || fail 'BarbershopCustomerManagement depo kimliğini ve yönetici yetkisini doğrula.'

get_fingerprint() {
    gh variable list --repo "$repo" --json name,value --jq '.[] | select(.name == "ANDROID_SIGNER_SHA256") | .value'
}

repo_root=$(cd -P -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
profile_dir=$(cd -P -- "${HOME:?}" && pwd)
signing_dir="$profile_dir/.berber-signing"
case "$signing_dir/" in
    "$repo_root/"*) fail 'İmzalama dizini depo dışında olmalı.' ;;
esac
[[ ! -L "$signing_dir" ]] || fail 'İmzalama dizini sembolik bağlantı olamaz.'
mkdir -p -- "$signing_dir"
[[ -d "$signing_dir" && -O "$signing_dir" ]] || fail 'İmzalama dizini bu kullanıcıya ait olmalı.'
chmod 700 -- "$signing_dir"
key_path="$signing_dir/berber-test.p12"
[[ ! -L "$key_path" ]] || fail 'Anahtar dosyası sembolik bağlantı olamaz.'
exec {lock_fd}<"$signing_dir"
flock -n "$lock_fd" || fail 'Bu bilgisayarda başka bir imza kurulumu çalışıyor.'

existing_fingerprint=$(get_fingerprint)
existing_secrets=$(gh secret list --repo "$repo" --app actions --json name --jq '.[].name')
if [[ -z "$existing_fingerprint" ]] && grep -Eq '^ANDROID_KEYSTORE_(BASE64|PASSWORD)$' <<< "$existing_secrets"; then
    fail 'GitHub’da parmak izi olmadan imza sırları var. Önce mevcut anahtarı doğrula.'
fi
if [[ ! -e "$key_path" ]]; then
    [[ -z "$existing_fingerprint" ]] || fail "GitHub’da imza kayıtlı. Özgün anahtarın yedeğini $key_path konumuna geri yükle."
    keytool -genkeypair -keystore "$key_path" -storetype PKCS12 -alias berber-test \
        -keyalg RSA -keysize 3072 -validity 10000 -dname 'CN=Berber Yonetimi Android Test'
fi
[[ -f "$key_path" && -O "$key_path" ]] || fail 'Anahtar bu kullanıcıya ait normal bir dosya olmalı.'
chmod 600 -- "$key_path"

unset signing_password BERBER_KEYTOOL_PASSWORD
trap 'unset signing_password' EXIT
IFS= read -rs -p 'Anahtarı doğrulamak ve GitHub’a kaydetmek için parolayı gir: ' signing_password </dev/tty
printf '\n' >&2
[[ -n "$signing_password" ]] || fail 'Anahtar parolası boş olamaz.'
if ! fingerprint=$(BERBER_KEYTOOL_PASSWORD="$signing_password" keytool -exportcert -keystore "$key_path" \
    -storetype PKCS12 -alias berber-test -storepass:env BERBER_KEYTOOL_PASSWORD | sha256sum); then
    fail 'Sertifika okunamadı. Anahtar parolasını ve anahtar dosyasını kontrol et.'
fi
fingerprint=${fingerprint%% *}
current_fingerprint=$(get_fingerprint)
if [[ -n "$current_fingerprint" && "${current_fingerprint,,}" != "$fingerprint" ]]; then
    fail 'GitHub farklı bir sertifikaya bağlı. İmza ayarları değiştirilmedi.'
fi
if [[ -z "$current_fingerprint" ]]; then
    gh variable set "$fingerprint_name" --repo "$repo" --body "$fingerprint"
fi
saved_fingerprint=$(get_fingerprint)
[[ "${saved_fingerprint,,}" == "$fingerprint" ]] || fail 'GitHub sertifika parmak izi doğrulanamadı.'

base64 -w0 < "$key_path" | GH_DEBUG= gh secret set ANDROID_KEYSTORE_BASE64 --repo "$repo"
printf '%s' "$signing_password" | GH_DEBUG= gh secret set ANDROID_KEYSTORE_PASSWORD --repo "$repo"
unset signing_password

saved_secrets=$(gh secret list --repo "$repo" --app actions --json name --jq '.[].name')
for secret in ANDROID_KEYSTORE_BASE64 ANDROID_KEYSTORE_PASSWORD; do
    grep -Fxq "$secret" <<< "$saved_secrets" || fail 'GitHub iki imza sırrını da doğrulayamadı.'
done
printf 'Android signing is ready.\nŞifreli anahtarın yedeğini al: %s\nSertifika SHA-256: %s\n' "$key_path" "$fingerprint"
