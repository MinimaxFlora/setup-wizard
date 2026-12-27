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

- [ ] `shellcheck -s bash files/zerowrt tests/run.sh` passes
- [ ] `shfmt -d -i 0 files/zerowrt tests/run.sh` is clean
- [ ] `bash tests/run.sh` passes
- [ ] New/changed behavior is covered by tests (or explained why not)
- [ ] Tested on real hardware / VM — device and firmware:
- [ ] Not tested on real hardware (mocked tests only)

## Safety checklist

- [ ] Configuration changes go through `uci`, not direct `/etc/config/*` edits
- [ ] Anything that can cut connectivity goes through
      `backup_network` + `apply_network` (120-second rollback stays armed),
      and the rollback path was exercised or is unchanged
- [ ] All input is validated before the first `uci` write
- [ ] Downloads remain checksum-verified; self-update still requires SHA-256
- [ ] No secrets (passwords, tokens, subscription URLs) in code, tests, or logs

## Documentation

- [ ] All five READMEs updated together (fully translated, no English fallback),
      or no user-facing change
- [ ] `docs/design.md` updated, or no architecture/`uci`/rollback/update change
