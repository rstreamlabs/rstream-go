#!/usr/bin/env bash
# See LICENSE file in the project root for license information.
# Run against a locally loaded candidate. All labeled containers and Docker
# events live in a dedicated daemon, which has no external network interface.
set -euo pipefail

: "${RSTREAM_CANDIDATE_IMAGE:?set to the locally loaded candidate image}"
root=$(cd "$(dirname "$0")/docker-recovery" && pwd)
dind_image="docker@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679"
engine_image="rstream/rstream-engine-ce@sha256:aa4eb38c564ea9d7c457587271e2640fb9a5bf08c373795a7c2b470676ca703e"
python_image="python@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
umask 077
fixture=$(mktemp -d)
daemon=
tags=()
cleanup() {
  if [[ -n "$daemon" ]]; then docker rm -fv "$daemon" >/dev/null || true; fi
  for tag in "${tags[@]}"; do docker image rm "$tag" >/dev/null || true; done
  rm -rf "$fixture"
}
trap cleanup EXIT
trap 'echo "Recovery fixture failed at line $LINENO" >&2' ERR
outer_id=$(docker image inspect -f '{{.Id}}' "$RSTREAM_CANDIDATE_IMAGE")
for image in "$dind_image" "$engine_image" "$python_image"; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image" >/dev/null
done
cp "$root"/{compose.yaml,engine.yaml,services.py,tunnels.yaml} "$fixture/"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -sha256 \
  -subj '/CN=engine.test' -addext 'subjectAltName=DNS:engine.test,DNS:*.t.engine.test' \
  -keyout "$fixture/key.pem" -out "$fixture/cert.pem" 2>/dev/null
python3 - "$fixture" <<'PY'
import base64, hashlib, hmac, json, secrets, sys, time
from pathlib import Path
root = Path(sys.argv[1])
def b64(value):
    return base64.urlsafe_b64encode(value).decode().rstrip("=")
secret = secrets.token_hex(32)
parts = [b64(json.dumps({"alg":"HS256","typ":"JWT"}).encode()),
         b64(json.dumps({"exp":int(time.time())+3600}).encode())]
parts.append(b64(hmac.new(secret.encode(), ".".join(parts).encode(), hashlib.sha256).digest()))
password = secrets.token_hex(32)
(root/"upstream.env").write_text("UPSTREAM_TOKEN="+secrets.token_hex(32)+"\nFILES_PASSWORD="+password+"\n")
(root/"files-password").write_text(password)
(root/"files-password").chmod(0o444)
export = root/"export"
export.mkdir()
export.chmod(0o755)
(export/"sample.txt").write_text("recovered document")
(export/"sample.txt").chmod(0o444)
(root/"cert.pem").chmod(0o444)
(root/"engine.env").write_text("RSTREAM_ENGINE_AUTH__JWT__TOKEN_JWT_SECRET="+secret+"\n")
(root/"client.env").write_text("RSTREAM_AUTHENTICATION_TOKEN="+".".join(parts)+"\n")
PY
daemon=$(docker run -d --privileged --network none -v "$fixture:/fixture:ro" \
  --entrypoint dockerd "$dind_image" --host=unix:///var/run/docker.sock)
inner() { docker exec "$daemon" docker "$@"; }
until inner info >/dev/null 2>&1; do
  if [[ $SECONDS -gt 90 ]]; then docker logs --tail 30 "$daemon"; exit 1; fi
  sleep 1
done
for pair in "engine=$engine_image" "python=$python_image" "cli=$RSTREAM_CANDIDATE_IMAGE"; do
  tag="rstream-recovery-${daemon:0:12}/${pair%%=*}:test"
  docker image tag "${pair#*=}" "$tag"
  tags+=("$tag")
done
docker image save "${tags[@]}" | docker exec -i "$daemon" docker image load >/dev/null
compose() {
  docker exec -e "AGENT_COMMAND=$agent_command" -e "ENGINE_IMAGE=${tags[0]}" -e "PYTHON_IMAGE=${tags[1]}" -e "CLI_IMAGE=${tags[2]}" \
    "$daemon" docker compose -p recovery -f /fixture/compose.yaml "$@"
}
wait_for() {
  local seconds=$1 end=$((SECONDS + $1))
  shift
  until "$@" >/dev/null 2>&1; do
    if (( SECONDS >= end )); then
      echo "Timed out after ${seconds}s waiting for $1" >&2
      "$@" >&2 || true
      compose ps -a >&2
      compose logs --tail 15 agent engine gate >&2
      return 1
    fi
    sleep 1
  done
}
agent_command='-v run --docker --watch'
compose up -d engine gate one two probe
compose exec -T probe cp /fixture/base.yaml /config/tunnels.yaml
fixture_ready() {
  compose exec -T probe python -c 'import socket,ssl; socket.create_connection(("gate",443),1).close(); ctx=ssl.create_default_context(cafile="/fixture/cert.pem"); ctx.wrap_socket(socket.create_connection(("engine",443),1),server_hostname="engine.test").close()'
}
wait_for 40 fixture_ready
loaded_id=$(inner image inspect -f '{{.Id}}' "${tags[2]}")
echo "Testing candidate $outer_id, loaded $loaded_id"
start_agent() {
  compose up -d --no-deps --force-recreate agent
  agent=$(compose ps -aq agent)
  started=$(inner inspect -f '{{.State.StartedAt}}' "$agent")
  test "$(inner inspect -f '{{.Image}}' "$agent")" = "$loaded_id"
}
timeout_count() {
  inner logs "$agent" 2>&1 | grep -F 'QUIC tunnel transport failed:' | grep -F 'TLS tunnel transport failed:' | grep -Ec 'context deadline exceeded|i/o timeout' || true
}
both_timed_out() { [[ $(timeout_count) -ge $1 ]]; }
healthy() { [[ $(inner inspect -f '{{.State.Health.Status}}' "$agent") == healthy ]]; }
unhealthy() { [[ $(inner inspect -f '{{.State.Health.Status}}' "$agent") == unhealthy ]]; }
gate_timeouts() { [[ $(compose exec -T gate sh -c 'wc -l < /tmp/timeouts') -ge $1 ]]; }

# Sample the CLI process between requests. Health probes can briefly open a
# relay for each of the two routes, so use the lowest of three readings.
agent_fd_count() {
  local count lowest=0 sample
  for sample in 1 2 3; do
    count=$(inner exec "$agent" sh -ec 'test -d /proc/1/fd && set -- /proc/1/fd/* && echo "$#"')
    [[ $count =~ ^[0-9]+$ ]] && (( count >= 4 )) || return 1
    if (( lowest == 0 || count < lowest )); then lowest=$count; fi
    if (( sample < 3 )); then sleep 1; fi
  done
  echo "$lowest"
}

test_routes() {
  wait_for 60 healthy
  compose exec -T probe python /fixture/services.py check
  test "$(inner inspect -f '{{.State.StartedAt}}' "$agent")" = "$started"
  test "$(inner inspect -f '{{.RestartCount}}' "$agent")" = 0
}
recover_routes() {
  local restored_at=$SECONDS
  compose exec -T gate touch /tmp/enabled
  test_routes
  echo "Both authenticated origins served in $((SECONDS - restored_at))s with $agent_command."
}
test_change_during_open() {
  # Give the first tunnel an independent path to the same Engine. Its route
  # must continue serving while the second control connection is blocked.
  compose exec -T probe python /fixture/services.py direct
  wait_for 30 tunnel_log one 'Tunnel updated'
  wait_for 60 compose exec -T probe python /fixture/services.py stable
  local previous
  previous=$(compose exec -T gate sh -c 'wc -l < /tmp/blocked')
  compose exec -T gate rm /tmp/enabled
  wait_for 45 gate_blocked "$((previous + 1))"
  compose exec -T probe python /fixture/services.py stable
  compose exec -T probe python /fixture/services.py replace
  wait_for 30 tunnel_log two 'Tunnel updated'
  wait_for 45 gate_blocked "$((previous + 2))"
  compose exec -T probe python /fixture/services.py stable
  compose exec -T probe python /fixture/services.py remove
  wait_for 30 tunnel_log two 'Tunnel removed'
  compose exec -T gate touch /tmp/enabled
  wait_for 45 compose exec -T probe python /fixture/services.py removed
  test "$(inner inspect -f '{{.State.StartedAt}}/{{.RestartCount}}' "$agent")" = "$started/0"
  echo 'An independent route served while its peer was opening, replaced and removed. Restoring egress preserved the removal.'
}

gate_blocked() { [[ $(compose exec -T gate sh -c 'wc -l < /tmp/blocked') -ge $1 ]]; }
tunnel_log() { inner logs "$agent" 2>&1 | grep -F "tunnel=$1" | grep -F "$2" >/dev/null; }

test_declarative_modes() {
  start_agent
  wait_for 70 both_timed_out 2
  recover_routes
  baseline_fds=$(agent_fd_count)
  echo "Two authenticated routes recovered after startup timeout. Agent file descriptors: $baseline_fds."
  for ((cycle=1; cycle<=${RSTREAM_RECOVERY_CYCLES:-1}; cycle++)); do
    previous=$(compose exec -T gate sh -c 'wc -l < /tmp/timeouts')
    compose exec -T gate rm /tmp/enabled
    wait_for 40 unhealthy
    # Let the post-disconnect transport attempt expire before restoring access.
    # Auto transport pins TLS after the first successful selection.
    wait_for 90 gate_timeouts "$((previous + 2))"
    recover_routes
    current_fds=$(agent_fd_count)
    echo "Two authenticated routes recovered after disconnection $cycle. Agent file descriptors: $current_fds (baseline $baseline_fds)."
    if (( current_fds > baseline_fds + 2 )); then
      echo "Agent retained more descriptors than the two transient route connections allow." >&2
      exit 1
    fi
  done
  compose exec -T gate rm /tmp/enabled
  wait_for 40 unhealthy
  inner stop -t 15 "$agent" >/dev/null
  test "$(inner inspect -f '{{.State.ExitCode}}' "$agent")" = 0
  compose exec -T gate touch /tmp/enabled
  test "$(inner inspect -f '{{.State.Running}}' "$agent")" = false
  wait_for 30 compose exec -T probe python /fixture/services.py offline
  echo 'SIGTERM stopped the agent cleanly during recovery.'

  # Start an independent lifecycle with egress disabled. SIGINT must interrupt an
  # in-flight handshake, including before the first transport timeout is logged.
  compose exec -T gate rm /tmp/enabled
  inner start "$agent" >/dev/null
  wait_for 40 unhealthy
  inner kill --signal INT "$agent" >/dev/null
  stopped_cleanly() { [[ $(inner inspect -f '{{.State.Running}}/{{.State.ExitCode}}' "$agent") == false/0 ]]; }
  wait_for 15 stopped_cleanly
  echo 'SIGINT interrupted startup and the process exited cleanly.'

  for agent_command in '-v run --docker' '-v run --apply /config/tunnels.yaml' '-v run --apply /config/tunnels.yaml --watch'; do
    start_agent
    wait_for 70 both_timed_out 2
    recover_routes
    previous=$(compose exec -T gate sh -c 'wc -l < /tmp/timeouts')
    compose exec -T gate rm /tmp/enabled
    wait_for 40 unhealthy
    wait_for 90 gate_timeouts "$((previous + 2))"
    recover_routes
    if [[ $agent_command == *'--apply /config/tunnels.yaml --watch' ]]; then test_change_during_open; fi
    inner stop -t 15 "$agent" >/dev/null
    test "$(inner inspect -f '{{.State.ExitCode}}' "$agent")" = 0
    wait_for 30 compose exec -T probe python /fixture/services.py offline
    compose exec -T gate rm /tmp/enabled
  done
}
test_docker_inventory() {
  agent_command='-v run --docker --watch --docker-socket unix:///discovery/docker.sock'
  compose up -d discovery
  compose exec -T gate touch /tmp/enabled
  start_agent
  test_routes
  compose stop -t 1 discovery
  wait_for 40 discovery_unavailable
  compose rm -sf two
  inner run -d --name new-service --network recovery_default \
    --env-file /fixture/upstream.env -v /fixture/services.py:/fixture/services.py:ro \
    --label rstream.tunnel.three.forward=8080 --label rstream.tunnel.three.host=three.t.engine.test \
    "${tags[1]}" python /fixture/services.py upstream three >/dev/null
  inner run --rm --network none --label rstream.tunnel.transient.forward=8080 "${tags[1]}" true
  compose exec -T probe python /fixture/services.py stable
  compose start discovery
  wait_for 45 compose exec -T probe python /fixture/services.py inventory
  wait_for 10 tunnel_log recovery-two-1-two 'Tunnel removed'
  # No lifecycle change to the workload: only its network attachment changes.
  inner network disconnect recovery_default new-service
  test "$(inner inspect -f '{{len .NetworkSettings.Networks}}' new-service)" = 0
  wait_for 75 tunnel_log new-service-three 'Tunnel removed'
  inner network connect recovery_default new-service
  wait_for 75 compose exec -T probe python /fixture/services.py inventory
  test "$(inner inspect -f '{{.State.StartedAt}}/{{.RestartCount}}' "$agent")" = "$started/0"
  test "$(inner logs "$agent" 2>&1 | grep -F 'tunnel=recovery-one-1-one ' | grep -Fc 'Tunnel created')" = 1
  if inner logs "$agent" 2>&1 | grep -F 'Tunnel created' | grep -F -- '-transient ' >/dev/null; then return 1; fi
  echo 'Docker discovery recovered additions and deletions across a Unix socket outage, then followed network detach and reattach.'
}
discovery_unavailable() { inner logs "$agent" 2>&1 | grep -F 'container inventory unavailable' | grep -F '/discovery/docker.sock' >/dev/null; }
case ${1:-all} in
  all) test_declarative_modes; source "$root/commands.sh"; test_docker_inventory ;;
  declarative) test_declarative_modes ;;
  discovery) test_docker_inventory ;;
  commands) source "$root/commands.sh" ;;
  *) echo "Expected all, declarative, commands, or discovery" >&2; exit 2 ;;
esac
