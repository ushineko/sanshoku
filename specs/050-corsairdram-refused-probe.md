# 050 — corsairdram: a probe the bus refused is not kept

**Issue**: #128

## Status: COMPLETE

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
- [x] Live: on the Linux test machine with the Dominators, a hotaru build on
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

Live, 2026-12-24, on the Linux test machine (four Dominator Platinum RGB
DDR5 modules, Raptor Lake SMBus 8086:7a23, lingering on). hotaru 2.4.1 on
this branch through a `go.work`, as `2.4.1-dram128-dev`, run by the user
service through a drop-in. A reboot, no restart afterwards:

```
10:59:10.702 systemd-logind: New session '1' of user ... class 'manager'
10:59:10.811 systemd: Started hotaru lighting service.
10:59:10.866 hotaru-dram128: hotaru 2.4.1-dram128-dev listening on .../hotaru.sock
10:59:10.871 hotaru-dram128: no device to draw on yet: unavailable: Razer Mouse Dock Pro
             at /dev/hidraw1 may not be opened by this user; ... permission denied
10:59:19.246 systemd-logind: New session '3' of user ... class 'user' and type 'wayland'
10:59:34.291 hotaru-dram128: drawing on Corsair Dominator Platinum RGB DDR5 (0x1B) at /dev/i2c-21
10:59:34.292 hotaru-dram128: drawing on Corsair Dominator Platinum RGB DDR5 (0x18) at /dev/i2c-21
10:59:34.292 hotaru-dram128: drawing on Corsair Dominator Platinum RGB DDR5 (0x1A) at /dev/i2c-21
10:59:34.292 hotaru-dram128: drawing on Corsair Dominator Platinum RGB DDR5 (0x19) at /dev/i2c-21
```

The service started 8.4 s before the session, as on the boot that lost the
memory with v0.8.0. All four modules drew Candle at 17.9 fps. The Razer
dock's line shows the seat ACL had not yet reached the nodes; the memory
bus's own refusal is not logged, since hotaru reports a scan error only when
it finds nothing.
