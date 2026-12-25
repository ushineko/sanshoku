# 051 — razer: only a node with a feature report is asked

**Issue**: #129

## Status: COMPLETE

## Executive Summary

The Razer drivers now ask only a node that declares the vendor page and a
feature report. A Mouse Dock Pro's keyboard interface declares the vendor
page for an input report only, and a feature request sent there reset the
dock. Reviewers should look first at `speaksRazer` in `razer/driver.go` and
`HasFeature` in `hidraw/report.go`.

## Context

`razer.Driver` (batteries) and `razer.Lights` (lighting) take every Razer
hidraw node that declares usage page 0xFF00 or 0xFF01 (specs 003, 043). A
Mouse Dock Pro (1532:00A4) presents three interfaces, and two of them match:

- Interface 0 declares 0xFF00 with a feature item: the control interface.
- Interface 1, the relayed keyboard, declares 0xFF00 for input report 0x0A
  only. It has no feature item.

A battery reader on v0.8.0 sends each request to both. On the Linux test
machine, a feature request to interface 1 failed with `protocol error` (a
stall) and the dock dropped off the bus 0.2 s later. This was reproduced
twice, and it matched the log:

- With nothing talking to the dock: 0 USB disconnects in 60 s.
- With a battery reader alone: 3 in 60 s.
- With a battery reader and hotaru drawing: one every 5 to 10 s.

hotaru drew on interface 0 only. It saw each reset as a device that went
away. After some time of resets, interface 0 stopped answering at all: every
frame timed out after 5 s, until the dock was replugged.

The disconnects began after a system upgrade (kernel 6.18.68, systemd
262.3, linux-firmware 20261124). Eight hours of the boot before it, with the
same hotaru and sanshoku, had no dock errors. Why the upgrade made the dock
reset is not known; asking the right node avoids it either way.

## Requirements

- R1. `hidraw.HasFeature` is a node predicate: the node declares a feature
  report. It walks the descriptor where there is one (main item, tag 0xB),
  and reads `Reports` where there is not (Windows).
- R2. `speaksRazer`, shared by both drivers, takes a node only when it
  declares page 0xFF00 or 0xFF01 and a feature report.
- R2.1. The feature report need not be on the vendor page. On Windows a
  Razer mouse's control collection lists its feature report on page 0x01.
- R3. No new read or write: the change is which nodes are asked.

## Acceptance Criteria

- [x] With the Mouse Dock Pro's real descriptors, interface 0 speaks Razer
  and interface 1 does not (`TestOnlyTheDocksControlInterfaceSpeaksRazer`).
  This test fails on v0.8.0.
- [x] A node without a descriptor, with a feature report on page 0x01,
  speaks Razer; one with a vendor input report only does not
  (`TestAControlCollectionWithoutADescriptorSpeaksRazer`).
- [x] `HasFeature` reads the descriptor first, and `Reports` without one
  (`TestHasFeature`).
- [x] `make test`, `make lint` and `make vuln` pass, and `docs/api.md` is
  current.
- [x] Live: on the Linux test machine with the dock, interface 1 is no
  longer a candidate. hotaru on this branch draws on the dock with no USB
  disconnect and no timeout, and a battery read on interface 0 answers while
  hotaru draws.

## Risks & Assumptions

- A Razer device whose control interface declares the vendor page but no
  feature report would no longer be found. The protocol is feature reports,
  so a control interface declares one; the existing driver and lighting
  tests pass unchanged with the new predicate.
- Fixtures are the dock's descriptors with no identity in them.
- A consumer still on v0.8.0 (hayami) keeps resetting the dock until it
  takes this release.
- Rollback: revert the commit. The old nodes are asked again, and a dock
  with a keyboard interface resets as before.

## Verification

Unit tests: see the criteria. `make test`, `make lint` (golangci-lint
v2.12.2, 0 issues), `make vuln` (no vulnerabilities) and `GOOS=windows go
vet ./hidraw/ ./razer/` pass.

Live, 2026-12-24, on the Linux test machine (Mouse Dock Pro 1532:00A4,
bcdDevice 1.01, kernel 6.18.68). The battery reader was stopped. hotaru
2.4.1 on this branch through a `go.work`, as `2.4.1-razer129-dev`, ran
under the user service through a drop-in. A probe built on this branch ran
`razer.Driver.Find` and `Batteries`.

Before the replug, the dock was still stuck from earlier resets. Interface 1
was no longer offered, but interface 0 timed out:

```
$ dockprobe input1
no candidate on input1
$ dockprobe input0
took 10.241s: batteries [] err asking a Razer device for 0x07/0x80:
  feature report on /dev/hidraw0: connection timed out
```

Waking the mouse did not change that. After a replug at 19:38:02:

```
kernel  19:38:02 usb 1-7.4: Product: Razer Mouse Dock Pro
hotaru  19:38:03 drawing on Razer Mouse Dock Pro at /dev/hidraw0
$ hotaru light list
Razer Mouse Dock Pro   9   Candle, 17.9 fps
$ dockprobe input0
took 141ms: batteries [{Mouse Dock Pro 100 true full ...}] err <nil>
hotaru  19:41:42 a frame was not acknowledged, carrying on: ...
  another program holds the Razer lock
```

From 19:38:02 to 19:42, there were no USB disconnects, no timeouts and no
reopening of the dock. The one frame that went unacknowledged was skipped
during the battery read, as the shared lock (spec 049) intends.
