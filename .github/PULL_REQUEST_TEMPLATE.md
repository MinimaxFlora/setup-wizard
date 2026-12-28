## Summary

<!-- What does this change, and why? Link related issues, e.g. Fixes #123. -->

## Type of change

- [ ] Bug fix
- [ ] New feature / menu entry
- [ ] Documentation or translation
- [ ] CI / repository maintenance
- [ ] Other:

## Testing

<!-- Be specific and honest: mocked tests, VM, or real hardware? -->

- [ ] `gofmt -l cmd internal` is clean
- [ ] `go vet ./...` passes
- [ ] `go test ./...` passes
- [ ] New/changed behavior is covered by tests (or explained why not)
- [ ] Tested on real hardware / VM — device and firmware:
- [ ] Not tested on real hardware (mocked tests only)

## Safety checklist

- [ ] Configuration changes go through `uci`, not direct `/etc/config/*` edits
- [ ] Anything that can cut connectivity is fully validated before the
      first `uci` write, applies immediately with no rollback timer, and
      the summary confirmation states the reconnect address
- [ ] All input is validated before the first `uci` write
- [ ] Downloads remain checksum-verified; self-update still requires SHA-256
- [ ] No secrets (passwords, tokens, subscription URLs) in code, tests, or logs

## Documentation

- [ ] All five READMEs updated together (fully translated, no English fallback),
      or no user-facing change
- [ ] `docs/design.md` updated, or no architecture/`uci`/network-apply/update change
