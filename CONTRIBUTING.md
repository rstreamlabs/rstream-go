# Contributing

Thanks for considering a contribution to `rstream-go`.

## Before opening a change

For small fixes, opening a pull request directly is usually fine. For larger changes to the public API, CLI behavior, or transport model, start with an issue or discussion so the shape of the change can be reviewed before implementation.

Planned CLI and protocol work is tracked in the [roadmap](roadmap/).

## Local setup and checks

Start with [Build from source](docs/001-building-from-source.md) for the required Go, Git and platform tools and a working local CLI. Run the following from the repository root before sending a pull request:

```bash
make ice-patch
go test -modfile=out/ice-patch/go.mod ./...
go test -modfile=out/ice-patch/go.mod -race ./...
go vet -modfile=out/ice-patch/go.mod ./...
```

The [verified ICE build procedure](tools/icepatch/README.md) explains the
preparation step and how consuming applications select the patched source.

From the repository root, run `make format` to format Go sources. It skips
`out/` and generated `*.pb.go` files. The first run installs `goimports` in
the Go binary directory if missing. To use an existing executable elsewhere,
run `make format GOIMPORTS="/path/to/goimports"`. Review the changes with
`git diff`.

If a change affects examples, documentation, or generated output, update the corresponding files in the same pull request.

Public pull requests do not automatically run the repository release/build workflows. Maintainers run CI after reviewing the change; include the local commands you ran in the PR description.

## CLI configuration changes

Tunnel options from `forward`, apply YAML and Docker labels must use
`cmd/rstream/internal/tunnelconfig` for shared normalization and validation.
WebTTY runtime options use the typed `webTTYBindings` catalog for CLI/YAML
correspondence. Preserve explicit false, zero and empty values when adapting an
input source. Validate the effective configuration before starting runtime I/O.

When adding an option, extend the source-equivalence tests and the option
coverage inventories in `tunnel_config_parity_test.go` or
`webtty_config_parity_test.go`. An option without an equivalent source must have
an explicit, justified exclusion in the inventory. Keep the CLI/YAML reference
tables current and reject unsupported spellings instead of adding compatibility
fallbacks.

## SDK development

### Ownership and synchronization

| Concern                | Repository practice                                                                                                               |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| Mutable state          | Give each field an owner or explicit synchronization rule. State whether a mutex, channel loop or immutable snapshot protects it. |
| Locks                  | Keep critical sections small. Release shared-state locks before blocking I/O, waiting for workers or invoking external callbacks. |
| Goroutines and timers  | Attach them to a bounded lifecycle with a stop signal and a join/completion path. The owner observes errors and shutdown.         |
| Channels               | Define who sends, closes and drains them, and bound buffered work. Cancellation must unblock blocked senders/receivers.           |
| Contexts and deadlines | Propagate them through setup and I/O. Retain the operation's resources until cancellation has completed.                          |
| Close/retry/revoke     | Make concurrent and repeated calls safe; prevent a retired generation from affecting its successor.                               |

For connection code, track partial reads/writes, final bytes returned with an
error and the difference between message boundaries and stream framing. Reuse
buffers in hot paths only while their previous operation has released ownership.
Choose limits for peers, pending operations, queues and leases before adding
background work.

### Tests for changed behavior

| Change                | Required evidence                                                                                                              |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Bug fix               | A regression through the owning public entry point that fails on the old behavior.                                             |
| Configuration choice  | Representative coverage of each path and source-parity tests where inputs share normalization.                                 |
| Concurrency/lifecycle | Parallel use, failure, cancellation, retry and shutdown under the race detector. Assert resource bounds as well as completion. |
| Protocol framing      | Partial/final I/O, malformed input, peer loss and supported stream/datagram paths.                                             |
| External dependency   | A real configured integration fixture for required backend behavior; keep optional skips explicit.                             |

Use deterministic barriers/channels to control concurrency tests rather than
sleeps for ordering. Follow the [test guide](test/README.md) for fixture setup,
then run the owning suites, race checks and vet from the prepared source graph.

## Stable releases

Follow [CLI release maintenance](.github/scripts/README.md) for candidate integrity, protocol compatibility, promotion and package-source configuration. The [whoami image](.github/scripts/README.md#publish-the-whoami-demo-image) has a separate workflow. A source check does not authorize publication.

## Style

Keep changes small, explicit, and idiomatic.

- follow the repository coding style in [CODING_STYLE.md](./CODING_STYLE.md)
- prefer focused pull requests over broad refactors
- keep public API changes intentional and documented
- update README or docs when user-facing behavior changes

## Protocol and dependency changes

The wire schema lives in `pb/rstream.proto`. Check the resolved QUIC,
WebTransport and MASQUE graph together when upgrading transport dependencies.

For FIPS dependency changes, confirm the module certificate and operating
environments, review the Security Policy and transport integration, and rerun
the standard and profile-specific checks (`make tests` and `make fips-test`). Rebuild both Linux architectures
and record their build metadata with the release.

## Generated code

Some files in this repository are generated. If you modify the corresponding source definitions, regenerate the derived files before opening the pull request.

## Security

WebTTY authentication or cryptographic changes need a security review and shared Go, JavaScript and C++ vectors for the supported suites. Preserve endpoint proofs, freshness, replay and downgrade rejection, and run the affected client/server combinations. Keep audit reports and release evidence outside the source tree.

Please do not disclose vulnerabilities in public issues. See [SECURITY.md](./SECURITY.md) for the reporting guidance used by this repository.
