package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// What the plugin knows of each day, for the notes of days and periods:
// the training context's row (the night that ended that morning, the
// day's activity), the night's times from its sleep session, the minutes
// the watch was worn, the workouts, and the user's baselines.

// nightInfo is the main sleep session of a day: the longest that ended on
// it (a night belongs to the day the user woke up).
type nightInfo struct {
	start, end time.Time
	minutes    float64
	awakeMin   *float64
	wakeCount  *float64
}

type dayRecord struct {
	date     time.Time
	row      ctxDay // the training context's row, zero when it has none
	night    *nightInfo
	wornMin  *float64 // minutes with heart-rate samples, estimated; nil without any
	workouts []ctxWorkout
	complete bool // the day is over
}

// partial says a day that is over was worn less than minWorn minutes: its
// steps and stress do not count in an average (its night does).
func (d *dayRecord) partial(minWorn float64) bool {
	return d.complete && (d.wornMin == nil || *d.wornMin < minWorn)
}

// counts says the day's activity counts in an average: over, and worn.
func (d *dayRecord) counts(minWorn float64) bool { return d.complete && !d.partial(minWorn) }

func (d *dayRecord) empty() bool {
	r := d.row
	return d.night == nil && d.wornMin == nil && len(d.workouts) == 0 && r.SleepMinutes == nil && r.Readiness == nil &&
		r.RestingHr == nil && r.SleepHrv == nil && r.Steps == nil && r.Stress == nil && r.TrainingLoad == nil
}

type baseline struct {
	ReadingDays int      `json:"reading_days"`
	Recent      *float64 `json:"recent"`
	LongTerm    *float64 `json:"long_term"`
}

type dayData struct {
	days      map[string]*dayRecord
	baselines map[string]baseline // resting_hr, sleep_hrv
}

// The minutes worn, cached for the days that are over: counting them
// reads every heart-rate sample, about 1440 a day.
const wearCacheName = "gosidian-zepp-wear.json"

// wearSettled is how many days back a day's samples are taken as final:
// a phone that synced late may still bring a day's samples.
const wearSettled = 2

// loadDays reads the days from..today (today included). A 0 of a day the
// watch was worn less than minWorn hours is no measure.
func (p *Plugin) loadDays(ctx context.Context, from, today time.Time, minWorn float64) (*dayData, error) {
	loc := today.Location()
	n := daysBetween(from, today) + 1
	if n > contextDays {
		return nil, fmt.Errorf("the days reach back %d days: at most %d", n, contextDays)
	}
	data := &dayData{days: map[string]*dayRecord{}, baselines: map[string]baseline{}}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		data.days[d.Format(time.DateOnly)] = &dayRecord{date: d, complete: d.Before(today)}
	}
	day := func(t time.Time) *dayRecord { return data.days[t.In(loc).Format(time.DateOnly)] }

	worn, err := p.wornByDay(ctx, from, today, today)
	if err != nil {
		return nil, err
	}
	for key, w := range worn {
		if w > 0 {
			data.days[key].wornMin = &w
		}
	}

	// The training context: the rows and the workouts.
	raw, err := p.readLibrary(ctx, "get_training_context", map[string]any{"days": n})
	if err != nil {
		return nil, err
	}
	for _, r := range contextRows(raw) {
		date, _ := r["date"].(string)
		nullUnworn(r, worn[date], minWorn)
	}
	b, _ := json.Marshal(raw)
	var c struct {
		Days     []ctxDay     `json:"days"`
		Workouts []ctxWorkout `json:"workouts"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("ZeppBridge's training context: %w", err)
	}
	for _, r := range c.Days {
		if d := data.days[r.Date]; d != nil {
			d.row = r
		}
	}
	for _, w := range c.Workouts {
		if d := data.days[w.Date]; d != nil {
			d.workouts = append(d.workouts, w)
		}
	}

	if err := p.loadNights(ctx, data, from, day); err != nil {
		return nil, err
	}
	raw, err = p.read(ctx, "get_baselines", map[string]any{"metrics": []string{"resting_hr", "sleep_hrv"}})
	if err != nil {
		return nil, err
	}
	b, _ = json.Marshal(raw)
	var bl struct {
		Baselines []struct {
			Metric string `json:"metric"`
			baseline
		} `json:"baselines"`
	}
	if err := json.Unmarshal(b, &bl); err == nil {
		for _, x := range bl.Baselines {
			data.baselines[x.Metric] = x.baseline
		}
	}
	return data, nil
}

// loadNights reads the sleep sessions back to the day from, naps too, and
// for the main one of each day its awakenings.
func (p *Plugin) loadNights(ctx context.Context, data *dayData, from time.Time, day func(time.Time) *dayRecord) error {
	ids := map[*dayRecord]string{}
	// ZeppBridge gives them newest first, 100 at most.
	const page, maxPages = 100, 20
	for offset, more := 0, true; more && offset < page*maxPages; offset += page {
		raw, err := p.read(ctx, "list_sleep_sessions", map[string]any{"limit": page, "offset": offset})
		if err != nil {
			return err
		}
		b, _ := json.Marshal(raw)
		var s struct {
			Sessions []struct {
				ID       string   `json:"sleepId"`
				Start    string   `json:"startTime"`
				End      string   `json:"endTime"`
				Duration *float64 `json:"durationMinutes"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(b, &s); err != nil {
			return fmt.Errorf("ZeppBridge's sleep sessions: %w", err)
		}
		more = len(s.Sessions) >= page
		for _, x := range s.Sessions {
			start, err1 := time.Parse(time.RFC3339, x.Start)
			end, err2 := time.Parse(time.RFC3339, x.End)
			if err1 != nil || err2 != nil {
				continue
			}
			if end.Before(from) {
				more = false
			}
			d := day(end)
			if d == nil || x.Duration == nil {
				continue
			}
			if d.night == nil || *x.Duration > d.night.minutes {
				d.night = &nightInfo{start: start, end: end, minutes: *x.Duration}
				ids[d] = x.ID
			}
		}
	}
	for d, id := range ids {
		// A session is the night only when the context has the day's main
		// sleep: a nap on a day without one is no night.
		if d.row.SleepMinutes == nil {
			d.night = nil
			continue
		}
		raw, err := p.read(ctx, "get_sleep_detail", map[string]any{"sleepId": id})
		if err != nil {
			return err
		}
		b, _ := json.Marshal(raw)
		var det struct {
			Sleep struct {
				Awake *float64 `json:"awake_minutes"`
				Wakes *float64 `json:"wake_count"`
			} `json:"sleep"`
		}
		if json.Unmarshal(b, &det) == nil {
			d.night.awakeMin, d.night.wakeCount = det.Sleep.Awake, det.Sleep.Wakes
		}
	}
	return nil
}

type wearCache struct {
	Version int                `json:"version"`
	Days    map[string]float64 `json:"days"`
}

func (p *Plugin) wearCachePath() string { return filepath.Join(p.set.DataDir, wearCacheName) }

func (p *Plugin) readWearCache() wearCache {
	c := wearCache{Version: 1, Days: map[string]float64{}}
	b, err := os.ReadFile(p.wearCachePath())
	if err != nil || json.Unmarshal(b, &c) != nil || c.Version != 1 || c.Days == nil {
		return wearCache{Version: 1, Days: map[string]float64{}}
	}
	return c
}

func (p *Plugin) writeWearCache(c wearCache) {
	b, _ := json.Marshal(c)
	tmp := p.wearCachePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, p.wearCachePath())
	}
}

// dropWearCache forgets the minutes worn: a sync of the days back may
// bring samples the cache did not count.
func (p *Plugin) dropWearCache() {
	p.wearMu.Lock()
	defer p.wearMu.Unlock()
	_ = os.Remove(p.wearCachePath())
}

// wornMinutes estimates the minutes a day's samples cover: a gap up to
// ten minutes between two samples was worn (the watch samples every
// minute, or every few), a longer one was not, and counts one minute.
func wornMinutes(ts []time.Time) float64 {
	sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
	worn := 0.0
	for i := range ts {
		gap := 1.0
		if i > 0 {
			if g := ts[i].Sub(ts[i-1]).Minutes(); g <= 10 {
				gap = g
			}
		}
		worn += gap
	}
	return min(worn, 24*60)
}

// wornByDay gives the minutes the watch was worn each day from..to, 0 when
// it was not: from the cache for the days settled, from the heart-rate
// samples for the others.
func (p *Plugin) wornByDay(ctx context.Context, from, to, today time.Time) (map[string]float64, error) {
	loc := today.Location()
	out := map[string]float64{}
	p.wearMu.Lock()
	cache := p.readWearCache()
	p.wearMu.Unlock()
	settled := today.AddDate(0, 0, -wearSettled)
	first := to.AddDate(0, 0, 1) // the first day to read; none when it stays after to
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		if v, ok := cache.Days[key]; ok && d.Before(settled) {
			out[key] = v
			continue
		}
		if d.Before(first) {
			first = d
		}
	}
	if first.After(to) {
		return out, nil
	}
	samples := map[string][]time.Time{}
	const page, maxPages = 200, 1000
	for offset, pages := 0, 0; pages < maxPages; offset, pages = offset+page, pages+1 {
		// A day either side: a sample's date may be another zone's.
		raw, err := p.readLibrary(ctx, "get_metric_records", map[string]any{"metric": "heart_rate", "source": "metric_samples",
			"startDate": first.AddDate(0, 0, -1).Format(time.DateOnly), "endDate": to.AddDate(0, 0, 1).Format(time.DateOnly),
			"limit": page, "offset": offset})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(raw)
		var r struct {
			HasMore bool `json:"hasMore"`
			Records []struct {
				Timestamp string `json:"timestamp"`
			} `json:"records"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, fmt.Errorf("ZeppBridge's heart-rate samples: %w", err)
		}
		for _, x := range r.Records {
			if t, err := time.Parse(time.RFC3339, x.Timestamp); err == nil {
				key := t.In(loc).Format(time.DateOnly)
				samples[key] = append(samples[key], t)
			}
		}
		if !r.HasMore || len(r.Records) == 0 {
			break
		}
	}
	fresh := map[string]float64{}
	for d := first; !d.After(to); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		out[key] = wornMinutes(samples[key])
		if d.Before(settled) {
			fresh[key] = out[key]
		}
	}
	if len(fresh) > 0 {
		p.keepWear(fresh, today)
	}
	return out, nil
}

// keepWear adds the days counted to the cache, which keeps a year.
func (p *Plugin) keepWear(days map[string]float64, today time.Time) {
	p.wearMu.Lock()
	defer p.wearMu.Unlock()
	cache := p.readWearCache()
	for k, v := range days {
		cache.Days[k] = v
	}
	for k := range cache.Days {
		if t, err := time.ParseInLocation(time.DateOnly, k, today.Location()); err != nil || t.Before(today.AddDate(-1, 0, 0)) {
			delete(cache.Days, k)
		}
	}
	p.writeWearCache(cache)
}
