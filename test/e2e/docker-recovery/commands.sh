# See LICENSE file in the project root for license information.
# Sourced inside the isolated recovery daemon after the fixture services start.
cli_image=${tags[2]}
client_key=$(inner run --rm --network none -v recovery-client:/home/rstream "$cli_image" \
  webtty identity create --identity-file /home/rstream/client.json --endpoint-identity)
server_key=$(inner run --rm --network none -v recovery-server:/home/rstream "$cli_image" \
  webtty identity create --identity-file /home/rstream/server.json --endpoint-identity)
compose exec -T gate touch /tmp/timeouts
prior=$(compose exec -T gate sh -c 'wc -l < /tmp/timeouts')
common=(--network recovery_default --env-file /fixture/client.env -e RSTREAM_ENGINE=engine.test:443
  -e SSL_CERT_FILE=/fixture/cert.pem -v /fixture/cert.pem:/fixture/cert.pem:ro)
inner run -d --name recovery-forward "${common[@]}" "$cli_image" -v forward one:8080 \
  --http --publish --host one.t.engine.test --output text >/dev/null
inner run -d --name recovery-files "${common[@]}" -v /fixture/export:/export:ro \
  -v /fixture/files-password:/password:ro "$cli_image" -v files /export \
  --host two.t.engine.test --password-file /password --output text >/dev/null
inner run -d --name recovery-shell "${common[@]}" -v recovery-server:/home/rstream "$cli_image" \
  -v webtty server --rstream --no-publish --name recovery-shell --transport plain \
  --e2e --identity-file /home/rstream/server.json --authorized-client-key "$client_key" >/dev/null

command_addresses=()
for service in recovery-forward recovery-files recovery-shell; do
  command_addresses+=("$(inner inspect -f '{{(index .NetworkSettings.Networks "recovery_default").IPAddress}}' "$service")")
done
commands_timed_out() {
  local address failures
  failures=$(compose exec -T gate tail -n "+$((prior + 1))" /tmp/timeouts) || return 1
  for address in "${command_addresses[@]}"; do
    grep -Fxq "$address" <<<"$failures" || return 1
  done
}

command_status() {
  for service in recovery-forward recovery-files recovery-shell; do
    inner inspect -f '{{.State.Running}}/{{.RestartCount}}' "$service" | grep -qx true/0 || return 1
  done
}
shell_result() {
  inner run --rm "${common[@]}" -v recovery-client:/home/rstream "$cli_image" \
    webtty exec --url rstrm://recovery-shell --transport plain --no-discovery \
    --identity-file /home/rstream/client.json --known-server-key "$server_key" -- printf recovery-shell-ok |
    python3 "$root/../webtty_exec_assert.py" recovery-shell-ok
}
command_probes() {
  compose exec -T probe python /fixture/services.py commands && shell_result && command_status
}
for phase in startup reconnect; do
  if ! wait_for 90 commands_timed_out; then
    for service in recovery-forward recovery-files recovery-shell; do inner logs --tail 12 "$service"; done
    exit 1
  fi
  compose exec -T gate touch /tmp/enabled
  wait_for 75 command_probes
  echo "Forward returned the protected origin, files returned the protected document and WebTTY returned authenticated command output after $phase."
  prior=$(compose exec -T gate sh -c 'wc -l < /tmp/timeouts')
  compose exec -T gate rm /tmp/enabled
done
inner stop -t 15 recovery-forward recovery-files recovery-shell >/dev/null
for service in recovery-forward recovery-files recovery-shell; do
  test "$(inner inspect -f '{{.State.ExitCode}}' "$service")" = 0
done
