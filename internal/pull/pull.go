// Package pull reads App Store Connect into the database, hourly and when asked.
//
// A pass reads the apps, then whatever analytics report instances have not been read. It keeps
// going where the last stopped, so a pass that is cut short — by a restart, or by Apple asking
// to slow down — loses nothing but time. See docs/app-store-connect.md.
package pull

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"appstoreanalytics/internal/asc"
	"appstoreanalytics/internal/store"
)

// Every is how often a pass runs on its own.
const Every = time.Hour

// Puller runs passes, one at a time.
type Puller struct {
	st  *store.Store
	asc *asc.Client
	// vendor is whose sales reports fill in, and "" when none do.
	vendor string
	log    *slog.Logger
	// rates reads what a dollar buys, and now is the time; fields so a test can stand in for
	// the web and the clock.
	rates   func(context.Context) (map[string]float64, error)
	now     func() time.Time
	wake    chan struct{}
	running atomic.Bool
	// reading is the part under way, "" between passes.
	reading atomic.Value
}

// New makes a puller for one account. vendor is whose sales reports fill in what analytics
// reports have not said yet, and "" for none.
func New(st *store.Store, client *asc.Client, vendor string, log *slog.Logger) *Puller {
	return &Puller{
		st: st, asc: client, vendor: vendor, log: log,
		rates: fetchRates, now: time.Now, wake: make(chan struct{}, 1),
	}
}

// Run passes until ctx is done: one now, one every hour, and one whenever Wake asks.
func (p *Puller) Run(ctx context.Context) {
	tick := time.NewTicker(Every)
	defer tick.Stop()
	for {
		p.Pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-p.wake:
		}
	}
}

// Wake asks for a pass now. It reports false when one is running already, which is the pass
// that was asked for.
func (p *Puller) Wake() bool {
	if p.running.Load() {
		return false
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return true
}

// Running reports whether a pass is under way.
func (p *Puller) Running() bool { return p.running.Load() }

// Reading is the part of the pass under way, such as store.PartAnalytics, and "" when none is.
func (p *Puller) Reading() string {
	s, _ := p.reading.Load().(string)
	return s
}

// Pass reads everything that is missing.
func (p *Puller) Pass(ctx context.Context) {
	if !p.running.CompareAndSwap(false, true) {
		return
	}
	defer p.running.Store(false)
	defer p.reading.Store("")
	started := time.Now()
	p.log.Info("sync started")

	var apps []store.App
	for _, part := range []struct {
		name string
		run  func() error
	}{
		{store.PartApps, func() (err error) { apps, err = p.apps(ctx); return err }},
		{store.PartAnalytics, func() error { return p.analytics(ctx, apps) }},
		{store.PartRates, func() error { return p.currencies(ctx) }},
		{store.PartSales, func() error { return p.sales(ctx) }},
	} {
		if p.vendor == "" && (part.name == store.PartRates || part.name == store.PartSales) {
			continue
		}
		p.reading.Store(part.name)
		err := part.run()
		if ctx.Err() != nil {
			p.log.Info("sync stopped: the server is stopping", "part", part.name)
			return
		}
		p.record(ctx, part.name, err)
		// Every later part would be refused the same way, and an empty one is not one that went
		// through.
		if refused(err) {
			return
		}
	}

	p.log.Info("sync finished", "took", time.Since(started).Round(time.Millisecond))
}

// record keeps how a part went, in the words the status page shows.
//
// Not for a part cut short by the server stopping, which neither went through nor failed, and
// whose last outcome stands until the next pass reads it again.
func (p *Puller) record(ctx context.Context, part string, err error) {
	why, details := reason(err)
	if err != nil {
		p.log.Warn("sync part did not go through", "part", part, "why", why, "error", err.Error())
	}
	if err := p.st.SetSyncState(ctx, part, why, details); err != nil {
		p.log.Error("sync state could not be kept", "part", part, "error", err.Error())
	}
}

// failure is an error with the sentence a person is shown instead of its own.
type failure struct {
	why string
	err error
}

func (f *failure) Error() string { return f.err.Error() }
func (f *failure) Unwrap() error { return f.err }

func explain(why string, err error) error { return &failure{why: why, err: err} }

// reason is the sentence a person is shown for err, "" for none, and the rest of what is known
// of it: "" too when the sentence already says all of it.
func reason(err error) (why, details string) {
	if err == nil {
		return "", ""
	}
	var f *failure
	if errors.As(err, &f) {
		why = f.why
	} else {
		why = asc.Why(err)
	}
	details = asc.Details(err)
	if strings.Contains(why, details) {
		details = ""
	}
	return why, details
}

// apps refreshes the list of apps, and returns those listed now, or every app known when the
// list could not be read.
func (p *Puller) apps(ctx context.Context) ([]store.App, error) {
	listed, err := p.asc.Apps(ctx)
	if err != nil {
		// Unlisted, the ones known are what there is to read, if anything can be.
		known, kerr := p.st.Apps(ctx)
		if kerr != nil {
			return nil, kerr
		}
		return known, err
	}
	saved := make([]store.App, 0, len(listed))
	for _, a := range listed {
		saved = append(saved, store.App{ID: a.ID, Name: a.Name, BundleID: a.BundleID, SKU: a.SKU})
	}
	// Only those listed now are read: an app transferred to another account, or deleted, is not
	// one App Store Connect answers about any more, and asking failed every pass. What was read
	// of it stays.
	return saved, p.st.SaveApps(ctx, saved)
}

// slowDown is whether Apple asked for fewer requests, which ends a part for this pass.
func slowDown(err error) bool { return asc.StatusOf(err) == http.StatusTooManyRequests }

// refused is a key App Store Connect will not take, which no other request will be either.
func refused(err error) bool { return asc.StatusOf(err) == http.StatusUnauthorized }
