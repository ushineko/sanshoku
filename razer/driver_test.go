package razer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ushineko/sanshoku"
	"github.com/ushineko/sanshoku/battery"
)

/*
fake is a Razer control node that is not one, carrying only the behaviours
spec 003 R3.1 lists and hayami measured:

  - It answers on one transaction ID and says not-supported on every other,
    as a device does on the IDs its model is not addressed by. OpenRazer picks
    the ID per model; the dock hayami measured answered some and not others.
  - With busy set, it says busy on every ID, as it does while the openrazer
    daemon is mid-exchange on the same node or the mouse has gone to sleep.

The settle time is zero here; the device's own need for it is not something a
fake can show.
*/
type fake struct {
	answers byte
	level   byte
	charge  byte
	busy    bool

	// thefts are replies another program leaves in the device's one reply
	// buffer, as a lighting service drawing frames does: each request takes
	// the next of them instead of its own answer, until they run out.
	thefts [][]byte

	// tried is the transaction ID of every request, in order.
	tried   []byte
	pending []byte
}

func (f *fake) SetFeature(_ context.Context, req []byte) error {
	body := req[1:]
	transaction, command := body[1], body[7]
	f.tried = append(f.tried, transaction)
	switch {
	case len(f.thefts) > 0:
		f.pending, f.thefts = f.thefts[0], f.thefts[1:]
	case f.busy:
		f.pending = echo(reply(statusBusy, command, 0), transaction)
	case transaction != f.answers:
		f.pending = echo(reply(statusNotSupported, command, 0), transaction)
	case command == commandBatteryLevel:
		f.pending = echo(reply(statusOK, command, f.level), transaction)
	default:
		f.pending = echo(reply(statusOK, command, f.charge), transaction)
	}
	return nil
}

// echo puts the request's transaction ID in a reply, as a device does.
func echo(out []byte, transaction byte) []byte {
	body := out[1:]
	body[1] = transaction
	body[crcAt] = crc(body)
	return out
}

func (f *fake) GetFeature(_ context.Context, out []byte) error {
	if f.pending == nil {
		return errors.New("nothing to read")
	}
	copy(out, f.pending)
	return nil
}

// dock is a Mouse Dock Pro speaking through f.
func dock(f *fake) *device {
	return &device{
		id:      sanshoku.Identity{Vendor: razerVendor, Product: productMouseDockPro, Name: "Razer Mouse Dock Pro"},
		timeout: defaultTimeout,
		fd:      f,
	}
}

/*
The transaction ID is found by trying, remembered, and kept through silence.

The first two IDs in the list say not-supported and the third answers, so the
search runs in order until one does. A second poll asks once, on the ID that
answered. Then the device goes busy: that is what a contended or sleeping
device says on the *right* ID, several times an hour, and it is no reading and
no error, and it does not send the driver searching the list again.
*/
func TestTheTransactionIDIsFoundRememberedAndKeptThroughBusy(t *testing.T) {
	answers := transactions[2]
	f := &fake{answers: answers, level: 0xFF, charge: 0x01}
	d := dock(f)

	found, err := d.Batteries(context.Background())
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, 100, found[0].Level)
	assert.Equal(t, battery.Full, found[0].State, "charging at 100 is full")
	assert.Equal(t, battery.KindMouse, found[0].Kind)
	assert.Equal(t, "Mouse Dock Pro", found[0].Name, "the battery is named after the node, without the vendor")
	assert.Equal(t, transactions[:3], f.tried[:3], "the list is tried in order until one answers")

	f.tried = nil
	_, err = d.Batteries(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []byte{answers, answers}, f.tried, "the search ran again on a device that had answered")

	f.busy, f.tried = true, nil
	found, err = d.Batteries(context.Background())
	require.NoError(t, err, "busy was reported as an error")
	assert.Empty(t, found)
	assert.Equal(t, []byte{answers}, f.tried, "a busy device made the driver search the list again")
}

// lightReply is the reply to a lighting command another program sent: the
// extended custom mode or frame (lights.go), with the status the device gave.
func lightReply(status, command byte) []byte {
	out := reply(status, 0, 0)
	body := out[1:]
	body[6], body[7] = classExtended, command
	body[crcAt] = crc(body)
	return out
}

/*
A reply another program left is not a reading and not a fault: the exchange is
asked again (sanshoku #126). The two replies are the ones a Basilisk Ultimate
gave a battery read while hotaru drew frames to it: the mode, accepted, and a
frame, refused.
*/
func TestAStolenReplyIsAskedAgain(t *testing.T) {
	answers := transactions[0]
	f := &fake{answers: answers, level: 0x89, thefts: [][]byte{
		lightReply(statusOK, commandModeExt),
		lightReply(statusFail, commandFrameExt),
	}}
	d := dock(f)

	found, err := d.Batteries(context.Background())
	require.NoError(t, err, "another program's reply was reported as this device's fault")
	require.Len(t, found, 1)
	assert.Equal(t, 54, found[0].Level)
	assert.Equal(t, []byte{answers, answers, answers}, f.tried[:3],
		"the stolen exchange was not asked again on the same ID")
}

/*
A reply is ours only when the transaction ID and the argument size match too
(spec 049 R5): one echoing the battery getter on another ID, or with another
size, is another program's question, and is asked again.
*/
func TestAReplyToAnotherTransactionOrSizeIsAskedAgain(t *testing.T) {
	answers := transactions[0]
	otherID := echo(reply(statusOK, commandBatteryLevel, 0x10), transactions[1])
	otherSize := reply(statusOK, commandBatteryLevel, 0x10)
	otherSize[1+5] = 0x03
	otherSize[1+crcAt] = crc(otherSize[1:])

	f := &fake{answers: answers, level: 0x89, thefts: [][]byte{otherID, otherSize}}
	d := dock(f)
	d.spoken, d.spokenKnown = answers, true

	found, err := d.Batteries(context.Background())
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, 54, found[0].Level, "a reply to another transaction or size was read as ours")
}

/*
When every try is taken it is ErrContended (spec 049 R6): no reading, an error
that names what the replies were to, and the transaction ID the device
answered on kept rather than searched for again.
*/
func TestRepliesStolenEveryTimeAreContended(t *testing.T) {
	answers := transactions[0]
	f := &fake{answers: answers, level: 0x89}
	d := dock(f)
	_, err := d.Batteries(context.Background())
	require.NoError(t, err)

	for range stolenTries {
		f.thefts = append(f.thefts, lightReply(statusOK, commandFrameExt))
	}
	f.tried = nil
	found, err := d.Batteries(context.Background())
	require.ErrorIs(t, err, ErrContended)
	assert.Contains(t, err.Error(), "0x0f/0x03", "the error does not say what the replies were to")
	assert.Empty(t, found)
	assert.Len(t, f.tried, stolenTries, "the level is tried %d times and the poll ends", stolenTries)
	for _, id := range f.tried {
		assert.Equal(t, answers, id, "a stolen reply sent the driver searching the IDs again")
	}

	f.tried = nil
	_, err = d.Batteries(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []byte{answers, answers}, f.tried, "the remembered ID was forgotten")
}

/*
lockLog is a guard that records each take and release among the device's own
calls, and refuses while refuse is set, as a lock another program holds does.
*/
type lockLog struct {
	events *[]string
	refuse bool
	waits  []time.Duration
}

func (l *lockLog) take(_ context.Context, wait time.Duration) (func(), error) {
	l.waits = append(l.waits, wait)
	if l.refuse {
		return nil, errLockBusy
	}
	*l.events = append(*l.events, "take")
	return func() { *l.events = append(*l.events, "release") }, nil
}

// logged is a fake that writes its set and get into the same log.
type logged struct {
	*fake
	events *[]string
}

func (l logged) SetFeature(ctx context.Context, req []byte) error {
	*l.events = append(*l.events, "set")
	return l.fake.SetFeature(ctx, req)
}

func (l logged) GetFeature(ctx context.Context, out []byte) error {
	*l.events = append(*l.events, "get")
	return l.fake.GetFeature(ctx, out)
}

/*
The lock is held from each request to its reply and let go before the next
(spec 049 R1, R2): a poll that searches all five IDs and then asks the charge
state takes it six times, never across two exchanges.
*/
func TestTheLockIsHeldForEachExchangeAndNoLonger(t *testing.T) {
	var events []string
	f := &fake{answers: transactions[4], level: 0xFF, charge: 0x01}
	d := dock(f)
	d.fd = logged{f, &events}
	g := &lockLog{events: &events}
	d.guard = g

	_, err := d.Batteries(context.Background())
	require.NoError(t, err)
	exchange := []string{"take", "set", "get", "release"}
	var want []string
	for range len(transactions) + 1 {
		want = append(want, exchange...)
	}
	assert.Equal(t, want, events)
	for _, w := range g.waits {
		assert.Equal(t, commandWait, w)
	}
}

/*
A lock held by another program for the whole wait is silence, as busy is: no
reading, no error, nothing written to the device (spec 049 R3).
*/
func TestABatteryReadWhoseLockIsHeldIsSilence(t *testing.T) {
	var events []string
	f := &fake{answers: transactions[0], level: 0xFF}
	d := dock(f)
	d.fd = logged{f, &events}
	d.guard = &lockLog{events: &events, refuse: true}
	d.spoken, d.spokenKnown = transactions[0], true

	found, err := d.Batteries(context.Background())
	require.NoError(t, err, "a held lock was reported as an error")
	assert.Empty(t, found)
	assert.Empty(t, events, "a request was sent without the lock")
}

/*
A refusal of the question that was asked is still the device's: `fail` that
echoes the battery getter is an error, not a theft.
*/
func TestARefusalOfTheBatteryGetterIsStillAnError(t *testing.T) {
	f := &fake{answers: transactions[0], thefts: [][]byte{
		reply(statusFail, commandBatteryLevel, 0),
	}}
	d := dock(f)
	d.spoken, d.spokenKnown = transactions[0], true

	_, err := d.Batteries(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refused")
}

/*
The Basilisk Ultimate on its cable is a mouse (spec 015), as it is through its
dongle. It was KindOther, so a consumer laying cells out by kind gave it a
generic cell beside an empty mouse slot.
*/
func TestTheBasiliskUltimateIsAMouseOnEitherLink(t *testing.T) {
	for _, product := range []uint16{productBasiliskUlt, productBasiliskWire} {
		f := &fake{answers: transactions[0], level: 0x80}
		d := &device{
			id:      sanshoku.Identity{Vendor: razerVendor, Product: product, Name: "Razer Basilisk Ultimate"},
			timeout: defaultTimeout,
			fd:      f,
		}
		found, err := d.Batteries(context.Background())
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Equal(t, battery.KindMouse, found[0].Kind, "product %#04x", product)
	}
}
