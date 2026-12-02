#!/bin/sh
set -eu
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

example=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
podman=$(command -v podman) || fail 'Podman must be installed.'
provider=$(command -v podman-compose) || fail 'podman-compose must be installed.'
case "$podman:$provider" in
    /*:/*) ;;
    *) fail 'Use absolute PATH entries for Podman and podman-compose.' ;;
esac

run_podman() {
    env -i HOME="$HOME" PATH="$PATH" \
        ${XDG_RUNTIME_DIR:+"XDG_RUNTIME_DIR=$XDG_RUNTIME_DIR"} \
        ${XDG_CONFIG_HOME:+"XDG_CONFIG_HOME=$XDG_CONFIG_HOME"} \
        ${XDG_DATA_HOME:+"XDG_DATA_HOME=$XDG_DATA_HOME"} \
        PODMAN_COMPOSE_PROVIDER="$provider" \
        FORT_SMOKE_REAL_PODMAN="$podman" FORT_SMOKE_SCRATCH="${scratch:-}" \
        "$podman" --remote=false "$@"
}

[ "$(run_podman info --format '{{.Host.Security.Rootless}}')" = true ] ||
    fail 'Run the fixture as a non-root user with rootless Podman.'
run_podman image exists docker.io/library/busybox:1.38.0 ||
    fail 'Pre-pull docker.io/library/busybox:1.38.0 into this user’s local Podman image store first.'

scratch=$(mktemp -d /tmp/fort-native-smoke.XXXXXXXXXX)
suffix=$(printf '%s' "${scratch##*.}" | tr '[:upper:]' '[:lower:]')
project=fort-native-smoke-$suffix
file_secret=$project-file
env_secret=$project-env
file_created=0
env_created=0
compose_attempted=0

run_compose() {
    run_podman compose --podman-path "$scratch/podman" --env-file /dev/null \
        -f "$scratch/compose.yaml" -p "$project" "$@"
}

cleanup() {
    status=$?
    trap - EXIT HUP INT TERM
    if [ "$compose_attempted" -eq 1 ] && ! run_compose down >/dev/null 2>&1; then
        printf 'Could not stop the disposable stack %s.\n' "$project" >&2
        status=1
    fi
    if [ "$env_created" -eq 1 ] && ! run_podman secret rm "$env_secret" >/dev/null 2>&1; then
        printf 'Could not remove dummy secret %s.\n' "$env_secret" >&2
        status=1
    fi
    if [ "$file_created" -eq 1 ] && ! run_podman secret rm "$file_secret" >/dev/null 2>&1; then
        printf 'Could not remove dummy secret %s.\n' "$file_secret" >&2
        status=1
    fi
    rm -rf -- "$scratch"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

cd "$scratch"
# Work on copies so the SELinux mount relabel does not affect the checkout.
cp "$example/check.sh" ./check.sh
sed "s/fort-native-smoke/$project/g" "$example/compose.yaml" > compose.yaml
cat > podman <<'RECORDER'
#!/bin/sh
set -eu
previous=
no_pull=0
for arg do
    case "$arg" in
        *fort-private-sample-*) : > "$FORT_SMOKE_SCRATCH/argv-failure"; exit 1 ;;
    esac
    case "$previous:$arg" in
        *:--pull=never|--pull:never) no_pull=1 ;;
    esac
    previous=$arg
done
case "${1:-}" in
    pull|build) : > "$FORT_SMOKE_SCRATCH/pull-failure"; exit 1 ;;
    create|run)
        if [ "$no_pull" -ne 1 ]; then
            : > "$FORT_SMOKE_SCRATCH/pull-failure"
            exit 1
        fi
        : > "$FORT_SMOKE_SCRATCH/create-seen" ;;
esac
exec "$FORT_SMOKE_REAL_PODMAN" --remote=false "$@"
RECORDER
chmod 700 podman

printf '%s' 'fort-private-sample-file' | run_podman secret create "$file_secret" - >/dev/null
file_created=1
printf '%s' 'fort-private-sample-env' | run_podman secret create "$env_secret" - >/dev/null
env_created=1

compose_attempted=1
compose_status=0
run_compose up -d || compose_status=$?
[ ! -e "$scratch/argv-failure" ] || fail 'A dummy secret value reached delegated Podman argv.'
[ ! -e "$scratch/pull-failure" ] || fail 'The provider did not honor the pre-pulled image policy.'
[ "$compose_status" -eq 0 ] || fail 'The disposable Compose launch failed.'
[ -e "$scratch/create-seen" ] || fail 'No delegated container creation was checked.'
[ "$(run_podman wait "$project-check")" = 0 ] || fail 'BusyBox did not receive both dummy secrets.'
run_podman logs "$project-check"
