package main

import (
	"context"
	"flag"
	"io"
	"time"

	"github.com/ushineko/sanshoku"
	"github.com/ushineko/sanshoku/all"
)

// resetWait bounds how long the bench looks for a device after resetting it.
// The Kraken Elite V2 was back in about a second on 2026-11-30 (spec 048).
const (
	resetWait = 10 * time.Second
	resetPoll = 200 * time.Millisecond
)

/*
reset resets every device that is a sanshoku.Resetter, or those of one driver,
then scans until the device is found and opens again, and prints how long that
took (spec 048, R5). It refuses without --yes: every program using the device
sees it go.
*/
func reset(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("reset", flag.ContinueOnError)
	fs.SetOutput(errOut)
	yes := fs.Bool("yes", false, "allow resetting a device")
	driver := fs.String("driver", "", "reset only this driver's devices")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*yes {
		writeln(errOut, "reset disconnects a device from every program using it; pass --yes to allow it")
		return 2
	}

	found, scanErr := sanshoku.Scan(ctx, all.Drivers()...)
	if scanErr != nil {
		writef(errOut, "scan: %v\n", scanErr)
	}
	code, resets := 0, 0
	for _, c := range found {
		if *driver != "" && c.Driver != *driver {
			continue
		}
		dev, err := open(ctx, c)
		if err != nil {
			continue
		}
		r, ok := dev.(sanshoku.Resetter)
		if !ok {
			_ = dev.Close()
			continue
		}
		resets++
		if !resetOne(ctx, out, c, r) {
			code = 1
		}
		_ = dev.Close()
	}
	if resets == 0 {
		writeln(out, "no device that can be reset")
	}
	return code
}

// resetOne resets one device and waits for it to come back.
func resetOne(ctx context.Context, out io.Writer, c sanshoku.Candidate, r sanshoku.Resetter) bool {
	writef(out, "%s  %s\n", c.Driver, c.Identity)
	if !step(ctx, out, "reset", r.Reset) {
		return false
	}
	start := time.Now()
	for time.Since(start) < resetWait {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(resetPoll):
		}
		if back(ctx, c) {
			writef(out, "  back: found and opened after %.1f ms\n", ms(time.Since(start)))
			return true
		}
	}
	writef(out, "  back: not found again within %s\n", resetWait)
	return false
}

// back reports whether a device of the same driver and name is found and
// opens. The node path may change across a reset, so it is not compared.
func back(ctx context.Context, was sanshoku.Candidate) bool {
	found, _ := sanshoku.Scan(ctx, all.Drivers()...)
	for _, c := range found {
		if c.Driver != was.Driver || c.Name != was.Name {
			continue
		}
		dev, err := open(ctx, c)
		if err != nil {
			continue
		}
		_ = dev.Close()
		return true
	}
	return false
}
