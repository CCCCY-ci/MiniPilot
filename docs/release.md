# Release checklist

[Contributing](../CONTRIBUTING.md) · [Validation results](validation.md)

## Build

Set the public version in `internal/buildinfo/version.go` and check the README download URLs. Run from a clean source tree with Python 3.10+, Go 1.22+ and a C compiler for the race detector.

```sh
go mod download
go mod verify
go test -race -count=1 ./...
go vet ./...
python -m unittest discover -s scripts
python scripts/privacy.py
python scripts/package.py --all
```

Omit `--all` to build just the host target and source archive. The full matrix covers Windows, macOS (darwin) and Linux on amd64 and arm64. Windows uses ZIP. Unix archives use tar.gz and preserve the executable bit. Release builds use `CGO_ENABLED=0`, trim paths and omit VCS metadata.

The script writes to `.local/`. It refuses to replace an existing artifact with different content. Keep private reports and older builds separate. Distribute only the reviewed archives and matching `MiniPilot-VERSION-SHA256SUMS.txt` file. Program archives also include an internal `SHA256SUMS` manifest, the MIT license and third-party notices. The source ZIP includes tests and build scripts.

## Privacy and integrity

Optionally put one project name, business label or other excluded term per line in `.local/private-terms.txt`. Configure this separately on each build machine. Keep credentials out of the file. It is excluded from the archives.

The scanner checks source, docs, configurations and samples for nonempty sample AppIDs, common credential formats, user directories, phone numbers, email addresses and local terms. Packaging checks the selected members again. Binary checks use a narrower set of markers and the local terms. A match stops packaging. Review the archive contents yourself, especially any images. Automated checks cannot detect every disclosure.

Compare archive digests with a trusted copy of the published manifest. In the download directory use `Get-FileHash -Algorithm SHA256 FILE` on Windows, `shasum -a 256 FILE` on macOS or `sha256sum FILE` on Linux. Checksums alone do not authenticate the publisher.

## Verify the installation

Packaging verifies archived bytes and Go target metadata. The native executable is tested in temporary Codex, Claude and Cursor homes for installation, repeat installation, content matching, upgrades and backup restoration. CI runs native checks on Windows, macOS and Linux and compares the source archive against Git. It does not publish automatically.

To roll back a skill, stop sessions using its executable. Move the current skill directory aside and move the directory returned as `backup` to the original `path`. Keep the backup until verification succeeds.

## Check the simulator

1. Record `status` and `page`. Confirm the IDE version, project and port before interacting.
2. Run the [counter test](acceptance.md) on a fresh sample. Inspect the exit code, assertions, images and report. Repeat with an existing output path to verify rejection before any action.
3. Verify a failed step stops further actions. Preflight cannot reserve disk space or undo earlier actions. After a timeout, check state before retrying.
4. Stop only your own sessions. Compare the daemon version reported by `status` after upgrades. Older versions may omit it.
5. Record the OS, model, fixture data, sample duration and observed behavior. Clearly distinguish native CLI tests, cross-compilation, simulator tests and physical device tests.

## Publish

Review the tracked files, license notices, CI results and version. Tag the exact verified commit. Attach the six binary archives, source ZIP and checksum manifest to the release. Recheck release visibility, asset sizes, links and digests after upload.
