# CLI release maintenance

CLI releases are built as immutable candidates and promoted separately after approval. Build workflows must not publish stable packages as a side effect of an ordinary source check.

Candidate builds compile the checked-in `*.pb.go` files on every platform.
The [source checks](../workflows/tests.yml) regenerate them with the pinned
Protobuf tools and reject differences. If a schema changes, commit the
regenerated files with it before requesting a candidate.

## Test release archives locally

From the repository root, with Bash, tar and shasum on `PATH`, run

```sh
test/release-candidate-isolation.sh
test/release-candidate.sh
```

The first test forces a failure and checks that existing builds survive.
The second creates CLI and FIPS fixtures in a temporary directory, restores
them and checks their contents. It also rejects a checksum for a different
archive. On macOS, it checks that the archive excludes local file metadata.
Both commands should exit successfully without publishing anything.

## Stable promotion

[Build release candidates](../workflows/cross-compile.yml) creates the artifacts
from a `candidate-vX.Y.Z` tag. Release Please creates this tag on the draft
commit and leaves `vX.Y.Z` absent. Pushing the latter would expose the Go
module before the CLI has been qualified.

[Promote stable releases](../workflows/promote-release.yml) requires
`stable-release` approval. It checks the candidate run, draft, source tag,
commit, artifact identities and archive checksum before creating `vX.Y.Z` on
that same commit. The module tag does not trigger a second build.

To rerun promotion, use the candidate run ID. For an npm-only recovery, select `npm_only` with that same candidate.
The full promotion verifies the native package API downloads before publishing the npm wrapper. An npm-only recovery checks the public downloads selected by the installer against the retained native archives. An existing package version must match the retained archive.

The npm candidate build and each new publication audit the CLI wrapper's
locked runtime dependencies. A high or critical finding, an unavailable audit
service or a timeout stops that step. Correct dependency findings in the npm
source and rebuild the candidate if its contents change. When the registry
already holds the exact archive, recovery verifies its integrity and resumes
the source update without publishing again.

MCP publication reads the version-specific Registry endpoint before and after publishing. An existing version must match the release manifest's server name, version and package descriptors.

When a client changes the wire protocol in `pb/rstream.proto`, verify against the
Engine version it requires. Release the Engine first if it must understand the
new client protocol. Confirm that the tagged CLI opens a control channel with
an authorized identity before stable promotion.

## Package source configuration

Release workflows obtain auxiliary package sources through repository secrets. This keeps non-public repository coordinates out of public source and logs.

| Secret | Use |
| --- | --- |
| `RELEASE_NPM_REPOSITORY` | npm distribution source, in `owner/name` format. |
| `RELEASE_WINGET_REPOSITORY` | Fallback WinGet manifest source, in `owner/name` format. |
| `GIT_TOKEN` | Authorized access to those release sources. |

Configure these in the release repository before using the affected build or promotion jobs. A missing source fails before checkout; it never selects the current repository as a fallback. Source configuration does not replace candidate integrity checks or the stable-release approval gate.

## WinGet community submission

The hosted fallback source and Microsoft’s community repository are separate distribution channels. After the stable Windows x64 and arm64 archives are published, prepare a matching manifest directory for `microsoft/winget-pkgs`.

Stable promotion adds a **WinGet Community Repository** checklist to the GitHub release notes. The release maintainer updates those two entries as the submission progresses.

1. Validate the version, archive checksums and ZIP contents for x64 and arm64. Submit the version directory as a pull request to [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs). Check the first box on the release and replace the submission instruction with the pull request link. If Microsoft requests changes, use that link to follow the same submission.
2. After Microsoft merges the manifests, refresh its default community source on Windows and look up the exact release version:

   ```powershell
   $version = Read-Host "Release version without the leading v"
   winget source list --name winget
   winget source update --name winget
   winget show --id rstream.rstream --exact --version $version --source winget
   ```

   Confirm the source argument is `https://cdn.winget.microsoft.com/cache`. When the lookup returns that exact package and version, check the second box and record the verification date in UTC. Keep the second box open while the version is missing or the lookup is unavailable.

The public install command is `winget install --id rstream.rstream --exact --source winget`. See the [Windows installation guide](https://rstream.io/docs/getting-started/installation/windows) for end-user installation paths.

## Publish the whoami demo image

[whoami](../../cmd/whoami) has its own version and publishes only to
`docker.io/rstream/whoami`. Its workflow creates no Git tag or CLI release.

1. Update [VERSION](../../cmd/whoami/VERSION) in the same PR as the server or
   image change. Review the Dockerfile and both native HTTP test results.
2. After merge, start [whoami demo image](../workflows/whoami.yml) from
   `main` and enter the exact version, without `v`. Check the commit,
   version and index digest in the build summary. Both Linux runners exercise
   the same retained OCI archive before the `stable-release` review.
3. Approve only the intended candidate. The job checks the current commit
   and archive checksum, then promotes the version and `latest` using
   `DOCKERHUB_TOKEN`. Check both tags from a signed-out client and run
   the [quick start](../../cmd/whoami/README.md) before updating the examples.

If publication stops partway through, rerun the failed job within 14 days
to reuse the archive. A conflicting version digest stops promotion. If the
archive expired or `main` moved after a partial publication, inspect both
tags and use a new version for a new build. Never replace a released version.
