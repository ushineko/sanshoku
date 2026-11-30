# 048 — A USB reset for the Kraken, and smaller bulk transfers

**Issue**: #124

## Status: COMPLETE

## Executive Summary

A new optional capability, `sanshoku.Resetter`, resets a device at its
transport; the Kraken implements it through a new `usbfs.Reset`. After a reset
the handle answers `ErrGone`, which consumers already rescan on. usbfs now
writes in 64 KiB transfers instead of 1 MiB, so a frame needs only an order-4
kernel allocation; frame times did not change. Review `nzxt/reset.go` (the
order of release, close and reset) and the `chunk` comment in `usbfs/usbfs.go`
first.

## Context

On 2026-11-30 a Kraken Elite V2's panel stopped drawing (#124). For about
seven hours `usbfs.Interface.Bulk` failed on dashboard frames of about
350 KB with `ENOMEM`, 6,190 times, in bursts. The machine had about 60 GB
available but was swapping heavily to zram. usbfs allocates one contiguous
kernel buffer per transfer (`chunk`, 1 MiB today), so a 350 KB frame is an
order-7 allocation. A fragmented machine cannot always satisfy that, and the
kernel logged no allocation warning.

When memory recovered, every bulk write succeeded again: about 10 frames a
second of about 210 KB, each written in full (strace). The panel stayed
frozen. These did not bring it back:

- drawing the dashboard again
- the cooler's readout and back (the readout drew, so the HID channel worked)
- closing the device and opening it again (a restart of the consumer)

`USBDEVFS_RESET` on the device node, as `usbreset 1e71:3012` sends it and
run by the desktop user without root, brought the panel back at once. The
consumer saw the device go and found it again. Pump and fan readings carried
on throughout, since they travel over HID.

## Requirements

- **R1 A reset in usbfs.** `usbfs.Reset(ctx, path)` opens the device node,
  sends `USBDEVFS_RESET` (`_IO('U', 20)`) and closes it. Off Linux it is
  `errors.ErrUnsupported`, as `Open` is.
- **R2 A reset capability.** The root package gains an optional capability,
  asked for with a type assertion like the others:

  ```go
  // Resetter is a device that can be reset at its transport. After Reset the
  // handle is closed and every call on it is ErrGone; Scan finds the device
  // again once it has come back.
  type Resetter interface {
      Reset(ctx context.Context) error
  }
  ```

  - R2.1 Reset releases the claimed panel interface and closes the HID node
    before the reset, so the device comes back with no stale claim.
  - R2.2 After Reset, every method on the handle returns an error that wraps
    `sanshoku.ErrGone`.
- **R3 The Kraken resets.** A Kraken handle with a USB path implements
  `Resetter`. That is the panel handle, since every model in `Known` has a
  panel and the panel is offered exactly when `hidraw.Node.USBPath` was
  found. A Kraken without one, such as on Windows, does not, so the
  assertion fails rather than the call.
- **R4 Smaller transfers.** `chunk` drops from 1 MiB to 64 KiB, a multiple
  of the 1024-byte packet. A 64 KiB transfer is an order-4 allocation. The
  constant's comment records the incident and the measurement from R6.
- **R5 The testbench.** `sanshoku-bench reset <device>` resets a device that
  implements `Resetter`, then scans until it is found again or 10 s pass. It
  prints the time the device took to come back.
- **R6 Cost measured.** The bench times panel frames at 64 KiB against
  1 MiB on the Kraken and the spec records both. A slower frame is
  acceptable only within about 10%.
- **R7 Docs.** README (changelog under Unreleased, the package table, the
  testbench), and `docs/design.md` for the capability, the frozen panel and
  what a reset does not keep. sanshoku has no hardware page for the Kraken's
  panel, so design.md carries it; `docs/devices.md` is generated.
- **R8 Diagnostics.** `sanshoku.Capabilities` names `"reset"` for a
  `Resetter`, so `sanshoku-bench scan` shows it.

## Acceptance Criteria

- [x] `make test`, `make lint`, `make check-api`, `make check-support`,
      `CGO_ENABLED=0 make build`, `go vet` and golangci-lint for windows
      pass.
- [x] Tests (no device): Reset closes the panel claim and the HID node
      before it resets (`TestAResetLetsGoBeforeItResets`); every call after
      Reset is `ErrGone` (`TestAfterAResetEveryCallIsGone`); a Kraken
      without a USB path does not satisfy `Resetter`
      (`TestThePanelIsOfferedOnlyWhereItCanBeReached`); a 350 KB write goes
      as 64 KiB transfers with the last one short
      (`TestAFrameGoesIn64KiBTransfers`); `Reset` off Linux is
      `errors.ErrUnsupported` (`TestResetIsUnsupportedOffLinux`, compiled
      by the windows vet and lint).
- [x] Live, a person watching: `sanshoku-bench reset --yes --driver nzxt`
      resets it as the desktop user, the device is found again, and a frame
      drawn after it shows. Time to return recorded.
- [x] Live: frame timing at 64 KiB and at 1 MiB recorded; 64 KiB within
      about 10%.
- [x] README and `docs/design.md` updated in the same branch (R7).

## Out of scope

- Resetting other devices. Each gets its own spec when it needs one, since
  most are reached through hidraw and their usbfs nodes are not covered by
  the udev rules.
- Resetting by itself on a run of failures. That is the consumer's call
  (hotaru#249 asks only for a reset on request).
- Waiting for the device to come back inside `Reset`. The library has no
  goroutines and the caller owns the rescan.

## Risks & Assumptions

- **Permission.** The reset needs write access to `/dev/bus/usb/BBB/DDD`.
  The NZXT rule in `docs/udev.md` already tags the USB device `uaccess`; an
  unprivileged `usbreset` worked on 2026-11-30.
- **Cooler state.** A reset re-enumerates the device but does not cut its
  power. Pump and fan curves set by another program may not survive (they do
  not survive a power cycle). The docs say so; restoring them is the
  consumer's concern.
- **Other users of the device.** The reset also detaches `usbhid` from the
  HID interface and rebinds it, so any other program holding the hidraw node
  sees it go. Only one program should drive the Kraken, as now.
- **The cause of the frozen panel is inferred**, not traced: a firmware state
  that the uploads left behind, cleared by a reset. If it recurs without a
  burst of failures, that inference is wrong.
- **R4 changes every bulk write** on the Kraken, animations included (9 to
  20 MB, about 150 to 300 transfers each). R6 measures it.
- **Rollback:** revert. `Resetter` is additive. The chunk size is one
  constant.

## Verification

### Bench runs (2026-11-30, Kraken Elite V2, firmware 1.2.12)

The consumer that normally draws on the panel was stopped, so the bench held
the panel alone. Both benches were built from the same commit, one with the
old `chunk`.

`sanshoku-bench screen --yes --frame --animate 10s` (raw frames, about
1.2 MB each):

| chunk | frames | rate | min | median | max |
|---|---|---|---|---|---|
| 1 MiB | 100 | 9.9 fps | 81.2 ms | 94.3 ms | 111.9 ms |
| 64 KiB | 99 | 9.8 fps | 91.2 ms | 93.6 ms | 126.8 ms |

`--q565` (motion frames, the size a dashboard sends):

| chunk | frames | rate | min | median | max |
|---|---|---|---|---|---|
| 1 MiB | 197 | 19.6 fps | 40.2 ms | 44.6 ms | 79.7 ms |
| 64 KiB | 195 | 19.4 fps | 39.6 ms | 42.7 ms | 86.2 ms |

The medians agree within 5%, so R6 holds.

`sanshoku-bench reset --yes --driver nzxt`, run as the desktop user, twice:

```
nzxt  NZXT Kraken Elite V2 (1e71:3012)
  reset: ok (143.0 ms)
  back: found and opened after 211.0 ms
```

```
nzxt  NZXT Kraken Elite V2 (1e71:3012)
  reset: ok (165.3 ms)
  back: found and opened after 213.6 ms
```

Each time it was followed by `screen --yes --frame --hold 8s`. The maintainer
watched the second run and confirmed that the gradient showed after the reset
and that the readout came back. Pump and fan curves set by another program
were applied again afterwards, as the design notes say.

`make vuln`: no vulnerabilities found. gitleaks on the new files: no leaks.
