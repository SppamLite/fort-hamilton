#!/bin/sh
set -eu
dir=${0%/*}
fail() {
    # Both providers can ignore a failed create and report a successful start.
    : >"$dir/failed"
    exit 125
}

case "$1" in
    --fort-check) exit 0 ;;
    pull | build) fail ;;
    run | create) ;;
    start)
        [ ! -e "$dir/failed" ] || exit 125
        exec "$FORT_LOCAL_PODMAN" --remote=false "$@"
        ;;
    *) exec "$FORT_LOCAL_PODMAN" --remote=false "$@" ;;
esac

# Both supported providers put service labels before pull_policy and the
# application command after it. Never interpret the application arguments.
op=$1
shift
service='' previous='' policy=''
for arg; do
    case "$previous" in
        --label)
            case "$arg" in
                com.docker.compose.service=*)
                    [ -z "$service" ] || fail
                    service=${arg#*=}
                    case "$service" in '' | *[!a-zA-Z0-9_.-]*) fail ;; esac
                    ;;
            esac
            ;;
        --pull)
            policy=$arg; break
            ;;
        *)
            case "$arg" in --pull=*)
                policy=${arg#*=}; break
                ;;
            esac
            ;;
    esac
    previous=$arg
done
[ "$policy" = never ] && [ -n "$service" ] || fail
file=$dir/service-$service
[ -f "$file" ] || fail
while IFS= read -r option; do
    set -- --secret "$option" "$@"
done <"$file"
"$FORT_LOCAL_PODMAN" --remote=false "$op" "$@" || fail
