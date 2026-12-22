#!/bin/sh
# Deploys one version of b3core: deploy.sh vX.Y.Z
#
# GitHub Actions calls it through a key whose authorized_keys line forces this
# command, so the version arrives in SSH_ORIGINAL_COMMAND. It pulls the
# images, applies the migrations, lets the roles log in, restarts the stack
# and checks it. When the check fails, the previous version runs again.
#
# For a test on one machine: B3CORE_SOURCE=<folder of compose.yaml> and
# B3CORE_PULL=0 use local files and images.
set -eu

tag="${1:-${SSH_ORIGINAL_COMMAND:-}}"
if ! printf '%s' "$tag" | grep -Eqx 'v[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}'; then
	echo "deploy: want a version like v1.2.3" >&2
	exit 2
fi

home="$(cd "$(dirname "$0")" && pwd)"
env_file="$home/.env"
cd "$home"

exec 9>"$home/.deploy.lock"
if ! flock -n 9; then
	echo "deploy: another deploy is running" >&2
	exit 1
fi

if [ ! -f "$env_file" ] || [ "$(stat -c %a "$env_file")" != 600 ]; then
	echo "deploy: $env_file must exist with mode 600" >&2
	exit 1
fi
value() { sed -n "s/^$1=//p" "$env_file" | tail -n 1; }
for name in POSTGRES_PASSWORD MIGRATOR_PASSWORD APP_DB_PASSWORD ADMIN_DB_PASSWORD INGEST_DB_PASSWORD RELAY_DB_PASSWORD; do
	# Passwords go into connection addresses and SQL, so only letters and digits.
	if ! value "$name" | grep -Eqx '[A-Za-z0-9]{24,128}'; then
		echo "deploy: $name must be 24 to 128 letters and digits" >&2
		exit 1
	fi
done

release="$home/releases/$tag"
mkdir -p "$release"
for file in compose.yaml initdb.sh; do
	if [ -n "${B3CORE_SOURCE:-}" ]; then
		cp "$B3CORE_SOURCE/$file" "$release/$file"
	else
		curl -fsSL --proto '=https' --max-time 60 -o "$release/$file" \
			"https://raw.githubusercontent.com/adirkuhn/b3core/$tag/deploy/$file"
	fi
done
chmod 755 "$release/initdb.sh"

# The first argument of compose is the version; drop it before docker sees it.
compose() {
	version="$1"
	shift
	B3CORE_TAG="$version" docker compose --project-name b3core --project-directory "$home/releases/$version" \
		--env-file "$env_file" -f "$home/releases/$version/compose.yaml" "$@"
}

healthy() {
	for _ in $(seq 30); do
		if compose "$1" exec -T web sh -c \
			'wget -qO /dev/null http://api:8080/readyz && wget -qO /dev/null http://admin:8081/readyz && wget -qO /dev/null http://127.0.0.1:8080/'; then
			return 0
		fi
		sleep 2
	done
	return 1
}

previous="$(cat "$home/.deployed" 2>/dev/null || true)"
echo "deploy: $tag (running: ${previous:-none})"

if [ "${B3CORE_PULL:-1}" != 0 ]; then
	compose "$tag" --profile migrate pull --quiet
fi
compose "$tag" up -d --wait postgres nats
compose "$tag" --profile migrate run --rm migrate

# The migrations create the roles without a login. Passwords travel on
# standard input, never on a command line.
{
	echo "\\set app '$(value APP_DB_PASSWORD)'"
	echo "\\set admin '$(value ADMIN_DB_PASSWORD)'"
	echo "\\set ingest '$(value INGEST_DB_PASSWORD)'"
	echo "\\set relay '$(value RELAY_DB_PASSWORD)'"
	cat <<'SQL'
ALTER ROLE b3core_app LOGIN PASSWORD :'app';
ALTER ROLE b3core_admin LOGIN PASSWORD :'admin';
ALTER ROLE b3core_ingest LOGIN PASSWORD :'ingest';
ALTER ROLE b3core_relay LOGIN PASSWORD :'relay';
SQL
} | compose "$tag" exec -T postgres psql -q -v ON_ERROR_STOP=1 -U postgres -d b3core

if compose "$tag" up -d --remove-orphans && healthy "$tag"; then
	echo "$tag" >"$home/.deployed"
	echo "deploy: $tag is live"
	exit 0
fi

echo "deploy: $tag did not start or failed its health check" >&2
compose "$tag" logs --tail 50 api admin web >&2 || true
if [ -n "$previous" ] && [ -d "$home/releases/$previous" ]; then
	echo "deploy: starting $previous again" >&2
	compose "$previous" up -d --remove-orphans
	healthy "$previous" || echo "deploy: $previous is not healthy either" >&2
fi
exit 1
