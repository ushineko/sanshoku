# 049 — Razer: the shared device lock, and replies that are not ours

**Issue**: #126

## Status: INCOMPLETE

## Context

A Razer device keeps one reply. An exchange is a pair of feature reports: a
set, a settle of 70 ms (below about 50 ms the get returns the previous
answer; hayami measured it on the Mouse Dock Pro), and a get. A second
program that writes to the device between the set and the get leaves its
own reply in the slot.

On a Windows 11 desk, hayami 0.26.3 (sanshoku v0.7.0) reads the batteries of
a Basilisk Ultimate on its dongle (1532:0088) and of a Mouse Dock Chroma
(1532:007E). hotaru's lighting service draws Breathing to both at 17.5 frames
a second, through this module's `razer` lighting driver. A frame every 57 ms
lands inside every 70 ms settle. Bench, 120 polls a second apart, hotaru
running:

| | Basilisk Ultimate | Mouse Dock |
|---|---|---|
| v0.7.0 | 0 read, 112 errors, 8 silent | 0 read, 114 errors, 6 silent |
| v0.7.0 + 3 tries on a stolen reply | 0 read, 120 silent | 120 silent |

The errors are hotaru's replies: `a Razer reply to 0x0f/0x02, which is not a
battery getter` and `a Razer device refused 0x0f/0x03` (the extended custom
mode and custom frame). With hotaru's service stopped, the same build read
the Basilisk at 54 % on every poll. Trying again does not help when the other
program writes faster than one exchange takes: only taking turns does.

The "read" column is weaker evidence than it looks. Later the same day the
Basilisk answered `04` (no response) to every request with hotaru stopped,
because it was asleep. When it fell asleep is not known, so a "0 read" row
may be partly the sleep. The errors are not: a sleeping mouse sends no
replies to hotaru's frames.

### How other programs take turns

- **Windows has a convention.** OpenRGB holds the named mutex
  `Global\RazerLinkReadWriteGuardMutex` around every report it sends to or
  reads from a Razer device (`Controllers/RazerController/RazerDeviceGuard.cpp`,
  merged 2024-07-07 as MR 2426). uncoil and PadForge take the same name around
  each request and its reply. Razer's own software (Synapse) is not known to
  take it: uncoil's notes say "appears to share it (not confirmed)", and
  BatteryInfo's protocol notes say Synapse does not.
- **A second name exists and is not the convention.**
  `Global\RazerReadWriteGuardMutex` (no "Link") guards Razer's PWM fan
  controller in LibreHardwareMonitor (`Hardware/Mutexes.cs`) and in
  FanControl.Razer, whose code calls it "not standard". OpenRGB's MR
  description names it, but the merged code uses the "Link" name. PadForge
  reviewed both and takes only OpenRGB's.
- **The lock's grain was measured.** uncoil holds it per request and reply,
  never per frame. Holding it for a whole keyboard frame (about 55 ms) took a
  mouse beside it from 29.7 to about 12 frames a second. Waits are bounded:
  uncoil waits 25 ms for a frame and skips the frame on a timeout;
  LibreHardwareMonitor waits 250 ms for its Razer commands.
- **Its security decides who can share it.** LibreHardwareMonitor, Aurora and
  PadForge create it with a rule giving Everyone full control; OpenRGB with a
  null DACL. A mutex created with default security by one account cannot be
  opened by another. On the desk hotaru runs as `NT SERVICE\hotaru` and hayami
  as the signed-in user, so whichever starts first would lock the other out.
- **Linux has no convention.** OpenRazer serialises inside its kernel driver;
  OpenRGB takes no lock on Linux. hayami and hotaru both reach the device
  through this module's `hidraw` transport, so a lock this module holds is a
  lock both take.
- **A reply is ours only when everything echoed matches.** BatteryInfo's notes
  (built from OpenRazer, OpenRGB and Synapse's code and logs) accept a reply
  only when the transaction ID, class, command and size match, and the CRC
  checks. A foreign reply that matches all of them is the same question, and
  its answer is as good as ours.

### Precedent here

`pawnio.Lock` already takes the named mutexes other programs share for the
SMBus and the Super I/O chip "as OpenRGB, LibreHardwareMonitor and HWiNFO
name them". `docs/design.md`'s "A driver does not lock a device against
other processes" means a driver does not invent its own exclusion. Taking a
lock other programs already share is the exception `pawnio` set, and this
spec extends it to Razer.

## Requirements

- **R1 The lock, on Windows.** Every Razer exchange (the battery driver's
  getters, and the lighting driver's `send` and `query`) holds
  `Global\RazerLinkReadWriteGuardMutex` from its set to its final get, and
  releases it before the next exchange. The lock is never held across two
  exchanges, a frame, an ID search or a settle between polls.
  - Opened for waiting only (`SYNCHRONIZE`) when it exists. Otherwise it is
    created with a DACL that gives Everyone `SYNCHRONIZE` and
    `MUTEX_MODIFY_STATE`, so a service and a signed-in user share it
    whichever comes first. It is not given full control: no program needs
    to change its security.
  - A wait that returns `WAIT_ABANDONED` owns the mutex and goes on.
  - The goroutine stays on its OS thread from the wait to the release, as in
    `pawnio.Lock`.
- **R2 The lock, on Linux.** The same exchanges hold an exclusive `flock` on
  the hidraw node's open file, taken without blocking and retried until the
  wait runs out. Any program that opens the node through sanshoku takes it;
  nothing else does, which this spec accepts.
- **R3 Bounded waits.** A lighting report waits at most 25 ms (uncoil) and
  returns `ErrBusy` (or the lighting package's equivalent) on a timeout, so the
  caller skips the frame and the next one carries the newest colour. A battery
  getter waits at most 250 ms (LibreHardwareMonitor's Razer wait), and a
  timeout is silence (`errSilent`), as busy is.
- **R4 Where the lock cannot be had.** If the mutex can be neither opened nor
  created, or the node does not accept `flock`, the exchange goes on without
  the lock. The library has no log to say so in; R5 still applies, and R6 is
  what a consumer sees if the collisions that follow take every reply.
- **R5 A reply is ours only when it says so.** The battery driver accepts a
  reply only when its transaction ID, class, command and argument size match
  the request. Otherwise the reply is another program's. This includes a
  `fail` status echoing someone else's command, which says nothing about
  ours. Synapse writes without the lock, so the exchange is tried again, up
  to `stolenTries` within its deadline, as on this branch.
- **R6 A device that is always taken is reported, not hidden.** When every try
  of a battery getter gets another program's reply, the poll returns no
  reading and an error that wraps a new exported sentinel, `razer.ErrContended`.
  The error names the class and command the reply was to, so a consumer can
  say why a device is missing. Busy and timeout stay silent, as now.
- **R7 One implementation of the named mutex.** The Windows wait, the
  thread pinning and the abandoned case move from `pawnio.Lock` to an
  internal package used by both. `pawnio.Lock` keeps its signature, its 2 s
  wait and its current security, which this spec does not change.
- **R8 Documentation.** `docs/design.md` records the exception: a driver takes
  a lock other programs already share, under the name they use, and invents
  none, except where no convention exists and only sanshoku programs share
  the transport (Linux, R2). `docs/contention.md` records the bench below.
  The changelog under `### Unreleased` names `ErrContended` and the behaviour
  change.

## Acceptance Criteria

- [x] AC1 A battery exchange holds the lock from set to get and releases it
      after, and a lighting `send` and `query` likewise. Unit test through a
      lock stand-in that records take and release around the fake device's
      calls. (`TestTheLockIsHeldForEachExchangeAndNoLonger`,
      `TestEachReportOfAFrameHoldsTheLock`,
      `TestTheReceiversQuestionHoldsTheLock`; each fails with the lock call
      removed.)
- [x] AC2 The lock is not held between exchanges: an ID search of five IDs
      takes and releases it five times. Unit test.
      (`TestTheLockIsHeldForEachExchangeAndNoLonger`: five IDs and the
      charge state, six takes and releases, none overlapping.)
- [x] AC3 A lighting report whose wait runs out is skipped with the busy error,
      and no report is written. A battery getter whose wait runs out is
      silence. Unit tests with a lock stand-in that refuses.
      (`TestAFrameWhoseLockIsHeldIsSkippedAndSentNextTime`: `hidraw.ErrSilent`;
      `TestABatteryReadWhoseLockIsHeldIsSilence`.)
- [x] AC4 A reply whose transaction ID, class, command or size differs from
      the request is tried again, and the reading comes back when a later try
      is ours. Unit test (exists on this branch for class and command; extend
      it to the transaction ID and size). (`TestAStolenReplyIsAskedAgain`,
      `TestAReplyToAnotherTransactionOrSizeIsAskedAgain`.)
- [x] AC5 Every try stolen returns no reading and an error wrapping
      `ErrContended`, naming the class and command the reply was to; the
      remembered transaction ID is kept. Unit test.
      (`TestRepliesStolenEveryTimeAreContended`.)
- [x] AC6 A `fail` that echoes the battery getter itself is still an error.
      Unit test (exists on this branch).
      (`TestARefusalOfTheBatteryGetterIsStillAnError`.)
- [x] AC7 Windows: the mutex is created with a DACL a second account can open
      for waiting. Test on Windows that creates it, then opens it with
      `SYNCHRONIZE` from a restricted token. That means a test under a
      different SID, or reading the DACL back and asserting Everyone has
      `SYNCHRONIZE | MUTEX_MODIFY_STATE`.
      (`TestASharedMutexIsOneEveryAccountMayWaitOn` reads back
      `D:(A;;0x100001;;;WD)`; passed on the Windows 11 desk, 2026-12-17.
      Also seen across accounts: hotaru's service, as `NT SERVICE\hotaru`, and
      a probe run as the signed-in user took turns on the mutex, 60 of 60
      requests answered with the probe's own echo.)
- [x] AC8 Linux: two handles on the same node take turns. A test on a temporary
      file standing in for the node shows the second `flock` waits and then
      times out. (`TestTwoHandlesOnANodeTakeTurns`,
      `TestALockWaitEndsWithItsContext`.)
- [ ] AC9 Integration, on the hardware (the bench below): with hotaru's
      service built against this branch and running Breathing on the
      Basilisk Ultimate and the Mouse Dock, 120 battery polls read the
      Basilisk on at least 95 % of them, and hotaru's reported frame rate
      stays at or above 16 fps.
      **Not met yet; the run on 2026-12-17 could not measure it.** With
      hotaru 2.3.2 built against this branch as the service: 0 of 120 polls
      read the Basilisk (120 silent), and hotaru drew 12.8–13.5 fps against
      16.8–17.5 before the bench. A probe then showed the mouse answering `04`
      (no response) to every request even with hotaru stopped: it was asleep.
      A sleeping mouse never answers, so the driver searched all five IDs on
      every poll, holding the lock five times a second. That is the likely
      cause of the frame rate's drop, not yet shown. The run has to be
      repeated with the mouse in use.
      2026-12-19: test builds of hayami and hotaru against this branch were
      installed on both desks. The doctor read the Basilisk on 10 of 10 runs
      on Windows and the Mouse Dock Pro on 20 of 20 on Linux, with hotaru
      streaming; before, both showed the stolen-reply error. That is not the
      bench: the frame rate was not measured. The operator decided to release
      without the bench and test the release on the desks.
- [ ] AC10 Integration, Windows, with OpenRGB running and drawing to the same
      Basilisk: the battery reads on at least 95 % of 120 polls.
      Pending: OpenRGB is not installed on the test desk, and the decision
      (2026-12-17) was to leave this open, not install it.
- [x] AC11 R7: `pawnio` and `razer` use one named-mutex implementation;
      `pawnio`'s tests and spec 044's behaviour are unchanged.
      (`internal/namedmutex`; `pawnio.Lock` keeps its 2 s wait, its default
      security and `ErrBusy`. pawnio's tests pass on Linux and on the
      Windows desk, apart from `TestNoPawnIOHere`, which expects no PawnIO
      and fails on a desk that has it, independent of this change.)
- [x] AC12 README changelog, `docs/design.md` and `docs/contention.md` updated
      in the same PR.

## Risks & Assumptions

- **Synapse does not take the lock.** Programs that do take turns with each
  other; Synapse still collides, and R5 and R6 are what is left. A consumer
  should not promise coexistence with Synapse.
- **A program that holds the mutex and never lets go** stalls every Razer
  program on the machine for the length of their waits. The waits are bounded
  (R3), so sanshoku degrades to skipped frames and silent or contended
  readings, and never hangs. The DACL lets any process wait on the mutex,
  and so hold it; that is the convention's cost, and the other tools accept
  it. Consumers whose threat models cover this (hayami's B4/B5) note it when
  they adopt this version.
- **The convention's name could change upstream.** OpenRGB's file is the source
  of record; the name is one constant with that file cited.
- **Linux `flock` only coordinates sanshoku programs.** OpenRGB, OpenRazer's
  daemon and anything opening the node directly ignore it. R5 covers them as
  well as it can.
- **Frame rate.** A battery poll holds the lock for about 70 ms once a poll;
  a 17.5 fps stream skips at most one or two frames then. AC9 measures it.
- **Rollback**: revert the PR; consumers stay on v0.7.0 until they bump.
- **Breaking change**: none to exported signatures. `ErrContended` is new;
  a reading that was an error ("not a battery getter", "refused") becomes
  `ErrContended`, which the changelog names.

## Alternatives Considered

- Trying again without a lock: measured above, it reads 0 of 120 while
  hotaru streams.
- `Global\RazerReadWriteGuardMutex` (LibreHardwareMonitor's): it guards one
  fan controller, and the lighting tools that would contend with a battery
  read (OpenRGB, uncoil, PadForge) take the "Link" name.
- A lock file under `/run/lock` or `$XDG_RUNTIME_DIR` on Linux: a service and
  a user do not share a runtime directory, and `/run/lock` needs a writable
  directory both can reach. Every program that matters already opens the node.
- Firmware effects in hotaru (`0F/02` set effect) instead of a frame stream:
  removes the stream for effects the firmware has, not for the rest. A hotaru
  issue, not this one.

## E2E Test Plan

Environment: the Windows 11 desk of #126 (Basilisk Ultimate on its dongle,
Mouse Dock Chroma), and the Linux desk with its Razer device.

1. Windows, hotaru's service built against this branch, Breathing on both
   devices: a bench binary on this branch polls 120 times a second apart and
   counts read, silent, contended. `hotaru light list` reads the frame rate
   during the run. AC9.
2. Same desk, hotaru's service stopped, OpenRGB running an effect on the
   Basilisk: the same bench. AC10.
3. Same desk, hayami built against this branch: `hayami-tui doctor` lists the
   Basilisk with hotaru running. Consumer check, recorded in hayami's PR.
4. Linux desk, hotaru animating the Razer device: the bench, 120 polls. R2.

### Prod visibility

Not applicable: a library. A consumer's `doctor` shows a contended device by
the `ErrContended` message (R6).

## Threat model delta

No consumer boundary changes inside sanshoku. The Windows mutex is a global
object any process can wait on (R1). hayami records it under its device
boundary when it adopts this version.

## Executive Summary

Every Razer request/reply pair now holds a lock that the other programs
on the machine already share: OpenRGB's named mutex on Windows, and an
`flock` on the hidraw node on Linux. A reply is accepted only when its
transaction, class, command and size match, and a device whose replies
are always taken returns `ErrContended`. On the desk the lock held across
the service and user accounts (60 of 60 replies were the probe's own).
Test builds on both desks read the battery beside hotaru's stream (10 of 10
and 20 of 20), but the AC9 bench, with its frame rate, was not run; the
release goes out without it, by the operator's decision. Reviewers should
start with `razer/driver.go` (`exchange`, `try`, `ours`) and
`internal/namedmutex`.
