# 050 — corsairdram: a probe the bus refused is not kept

**Issue**: #128

## Status: INCOMPLETE

## Executive Summary

`corsairdram` no longer keeps a probe that the bus refused, so Corsair memory
is found once the user may open the SMBus. A refusal is reported as
`ErrUnavailable`. Reviewers should look first at `probe` and `identify` in
`corsairdram/driver.go`, and the line between a refusal and an address a
kernel driver owns.

## Context

`corsairdram` is the one driver that reads to find (spec 042). To keep a
consumer that looks every few seconds off the memory bus, `probe` keeps each
adapter's result for the life of the process. `identify` treated a failed
open as "no module here", whatever the reason.

On a Linux machine with four Dominator Platinum RGB DDR5 modules, hotaru
2.4.1 (v0.8.0) showed no memory after a reboot:

- The user has lingering on, so the user service manager starts at boot.
- hotaru's service started at 16:37:38.18, while the seat belonged to the
  display manager's greeter. The `uaccess` ACL on `/dev/i2c-21` did not
  name the user yet.
- The user's session started at 16:37:49, and the ACL followed.
- The first probe was refused at every address, kept as "no modules", and
  never repeated. A restart of the service after sign-in found all four.

The cache dates from the driver's first commit (60e2d12). Earlier live checks
always followed a restart inside a signed-in session.

## Requirements

- R1. `identify` returns a refusal to open the bus (`sanshoku.IsPermission`)
  as an error. Any other failure to open, such as `EBUSY` for an address a
  kernel driver owns (a DDR5 SPD hub), stays "no module".
- R2. `probe` stops at the first refusal and keeps nothing for that adapter.
  Every address on a node that refuses the user would be refused too.
- R3. A probe that opened the bus is kept for the process, as before, empty
  or not.
- R4. `Find` reports a refused memory bus as `sanshoku.ErrUnavailable`,
  wrapping the refusal, and not as `ErrAbsent`. Candidates from other memory
  buses are still returned beside the error.
- R5. No new write, and no new read of a module: the change is in when the
  bus is probed again.

## Acceptance Criteria

- [x] A refused bus gives `ErrUnavailable`, with the permission error in the
  chain, and no candidates; probing stops at the first refusal
  (`TestARefusedBusIsProbedAgain`).
- [x] Once the bus opens, the next `Find` returns the modules, and the probe
  after that opens nothing (`TestARefusedBusIsProbedAgain`).
- [x] A refused bus does not hide modules on another memory bus
  (`TestARefusedBusDoesNotHideAnother`).
- [x] The existing probe tests pass unchanged: kernel-owned addresses are
  still no module, and a bus is still probed once
  (`TestFindProbesOnlyTheMemoryBusAndOnlyOnce`).
- [x] `make test` and `make lint` pass.
- [ ] Live: on the Linux test machine with the Dominators, a hotaru build on
  this branch, started before sign-in (a reboot with lingering on), draws on
  all four modules once the session starts, with no restart.

## Risks & Assumptions

- A consumer that scans every few seconds while the bus refuses it opens the
  node once per scan. The open fails at once, before any SMBus traffic, so
  the cost is one failed `open(2)` a scan.
- hotaru shows a scan error only when it found no device at all, so an
  `ErrUnavailable` beside other candidates adds no log lines there.
- On Windows the bus is PawnIO's; its open fails with `i2c.ErrNoI2C`, not a
  permission error, and is unchanged.
- Rollback: revert the commit. The old behaviour returns, and a restart after
  sign-in is the workaround.

## Verification

Unit tests: see the criteria. Both new tests fail against v0.8.0's driver and
pass with this change.

`make test`, `make lint` (golangci-lint v2.12.2, 0 issues), `GOOS=windows go vet
./corsairdram/ ./i2c/` and `make vuln` (no vulnerabilities) pass.

Live: pending.
