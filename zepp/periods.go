package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// The node zepp.periods: the days, the weeks (Monday to Sunday) or the
// months that end with the current one, each with the fields and the text
// of a note for a database of them. A day's note has its night (sleep,
// its times and stages, awakenings, readiness, resting heart rate and HRV
// against the user's baselines), its activity and how long the watch was
// worn, its workouts. A week's or a month's has the average, the least and
// the greatest of each value over the days that have one, and the
// difference from the period before. Steps and stress count only on the
// days that are over and were worn at least min_worn_hours (a day the
// watch was off half the time is no day of 2,000 steps); 0 steps is a
// measure only on such a day. The values are the training context's, the
// same as zepp.day's; it reaches 90 days back, so the periods that start
// earlier are left out (a database of periods keeps the older ones as
// notes).

const contextDays = 90

// A value of a period's table: how it is read from a day, written, and
// named in the note.
type periodMetric struct {
	key, field string
	value      func(d *dayRecord) *float64
	minutes    bool   // written as hours and minutes
	isClock    bool   // a time of day, in minutes since clock
	clock      int    // 12:00 for bedtimes, so that midnight does not split them
	unit       string // after the number
	digits     int    // of an average
	minMax     bool   // its least and greatest are fields too
	activity   bool   // counts only on a day over and worn
}

func clockOf(t time.Time, offset int, loc *time.Location) *float64 {
	l := t.In(loc)
	v := float64((l.Hour()*60+l.Minute()-offset+24*60)%(24*60)) + float64(l.Second())/60
	return &v
}

func nightClock(d *dayRecord, end bool, offset int) *float64 {
	if d.night == nil {
		return nil
	}
	t := d.night.start
	if end {
		t = d.night.end
	}
	return clockOf(t, offset, d.date.Location())
}

var periodMetrics = []periodMetric{
	{key: "sleepMinutes", field: "sleep_min", value: func(d *dayRecord) *float64 { return d.row.SleepMinutes }, minutes: true},
	{key: "sleepScore", field: "sleep_score", value: func(d *dayRecord) *float64 { return d.row.SleepScore }},
	{key: "deepMinutes", field: "deep_min", value: func(d *dayRecord) *float64 { return d.row.DeepMinutes }, minutes: true},
	{key: "remMinutes", field: "rem_min", value: func(d *dayRecord) *float64 { return d.row.RemMinutes }, minutes: true},
	{key: "awakeMinutes", field: "awake_min", value: func(d *dayRecord) *float64 {
		if d.night == nil {
			return nil
		}
		return d.night.awakeMin
	}, minutes: true},
	{key: "wakeCount", field: "wake_count", value: func(d *dayRecord) *float64 {
		if d.night == nil {
			return nil
		}
		return d.night.wakeCount
	}, digits: 1},
	{key: "bedtime", field: "bedtime", value: func(d *dayRecord) *float64 { return nightClock(d, false, 12*60) }, isClock: true, clock: 12 * 60},
	{key: "wakeTime", field: "wake_time", value: func(d *dayRecord) *float64 { return nightClock(d, true, 0) }, isClock: true},
	{key: "readiness", field: "readiness", value: func(d *dayRecord) *float64 { return d.row.Readiness }, minMax: true},
	{key: "restingHr", field: "resting_hr", value: func(d *dayRecord) *float64 { return d.row.RestingHr }, unit: " bpm", minMax: true},
	{key: "sleepHrv", field: "hrv", value: func(d *dayRecord) *float64 { return d.row.SleepHrv }, unit: " ms", minMax: true},
	{key: "steps", field: "steps", value: func(d *dayRecord) *float64 { return d.row.Steps }, activity: true},
	{key: "stress", field: "stress", value: func(d *dayRecord) *float64 { return d.row.Stress }, activity: true},
}

type periodWords struct {
	week, current, done, table, prevWeek, prevMonth, load, workouts, none, footer string
	counted, countedNone, partial1, partialN, regular, regularBed, regularWake    string
	labels                                                                        map[string]string
	short                                                                         [12]string // months, in a week's title
	weekdays                                                                      [7]string
	// a day's note
	night, nightNone, nightNoneYet, slept, score, stages, awake, wakes, wake1     string
	baseDay1                                                                      string
	base, baseNone, baseDays, dayLine, dayCurrent, dayWorn, dayPartial, dayUnworn string
	stepsSoFar, steps, stressAvg, loadDay, at, avgHr, dayFooter                   string
}

var periodIt = periodWords{
	week: "Settimana %d · %s", current: "In corso: %d giorni su %d.", done: "Completa: %d giorni.",
	table:    "| | Media | Min | Max | Giorni | %s |\n|---|---|---|---|---|---|\n",
	prevWeek: "Δ sulla settimana prima", prevMonth: "Δ sul mese prima",
	load: "**Carico** (totale): %s.", workouts: "**Allenamenti**: %s.", none: "nessuno",
	counted:     "**Passi e stress**: dai giorni chiusi portati almeno %d ore, %d su %d%s.",
	countedNone: "**Passi e stress**: nessun giorno chiuso portato almeno %d ore%s.",
	partial1:    ", 1 parziale", partialN: ", %d parziali",
	regular: "**Regolarità**: %s.", regularBed: "addormentamento ±%s", regularWake: "risveglio ±%s",
	footer: "_Medie dei soli giorni misurati: un giorno senza dato non conta come zero. Dati di Zepp letti con ZeppBridge._",
	labels: map[string]string{"sleepMinutes": "Sonno", "sleepScore": "Punteggio del sonno", "deepMinutes": "Sonno profondo",
		"remMinutes": "REM", "awakeMinutes": "Sveglio nella notte", "wakeCount": "Risvegli", "bedtime": "Addormentamento",
		"wakeTime": "Risveglio", "readiness": "Prontezza", "restingHr": "FC a riposo", "sleepHrv": "HRV notturna",
		"steps": "Passi", "stress": "Stress"},
	short:    [12]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
	weekdays: [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"},
	night:    "**Notte**: %s.", nightNone: "**Notte**: non rilevata.", nightNoneYet: "**Notte**: non ancora rilevata.",
	slept: "%s di sonno, dalle %s alle %s",
	score: "punteggio %s", stages: "profondo %s, REM %s", awake: "sveglio %s", wakes: "%s risvegli", wake1: "1 risveglio",
	base: "base %s, %s", baseNone: "base in costruzione", baseDays: "%d giorni di misure", baseDay1: "1 giorno di misure",
	dayLine: "**Giornata**%s: %s.", dayCurrent: " in corso", dayWorn: " (al polso %s)",
	dayPartial: " parziale (al polso %s, meno di %d ore: passi e stress fuori dalle medie)",
	dayUnworn:  " (orologio non al polso: passi e stress fuori dalle medie)",
	stepsSoFar: "%s passi finora", steps: "%s passi", stressAvg: "stress medio %s", loadDay: "carico %s",
	at: "alle", avgHr: "FC media",
	dayFooter: "_Dati di Zepp letti con ZeppBridge; ciò che non compare non è stato rilevato._",
}

var periodEn = periodWords{
	week: "Week %d · %s", current: "Under way: %d days of %d.", done: "Complete: %d days.",
	table:    "| | Average | Min | Max | Days | %s |\n|---|---|---|---|---|---|\n",
	prevWeek: "Δ on the week before", prevMonth: "Δ on the month before",
	load: "**Load** (total): %s.", workouts: "**Workouts**: %s.", none: "none",
	counted:     "**Steps and stress**: from the days over and worn at least %d hours, %d of %d%s.",
	countedNone: "**Steps and stress**: no day over and worn at least %d hours%s.",
	partial1:    ", 1 partial", partialN: ", %d partial",
	regular: "**Regularity**: %s.", regularBed: "bedtime ±%s", regularWake: "wake-up ±%s",
	footer: "_Averages of the measured days only: a day without a value does not count as zero. Zepp's data read with ZeppBridge._",
	labels: map[string]string{"sleepMinutes": "Sleep", "sleepScore": "Sleep score", "deepMinutes": "Deep sleep",
		"remMinutes": "REM", "awakeMinutes": "Awake in the night", "wakeCount": "Awakenings", "bedtime": "Bedtime",
		"wakeTime": "Wake-up", "readiness": "Readiness", "restingHr": "Resting HR", "sleepHrv": "Night HRV",
		"steps": "Steps", "stress": "Stress"},
	short:    [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	weekdays: [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	night:    "**Night**: %s.", nightNone: "**Night**: not measured.", nightNoneYet: "**Night**: not measured yet.",
	slept: "%s of sleep, from %s to %s",
	score: "score %s", stages: "deep %s, REM %s", awake: "awake %s", wakes: "%s awakenings", wake1: "1 awakening",
	base: "baseline %s, %s", baseNone: "baseline still building", baseDays: "%d days of readings", baseDay1: "1 day of readings",
	dayLine: "**Day**%s: %s.", dayCurrent: " under way", dayWorn: " (worn %s)",
	dayPartial: " partial (worn %s, under %d hours: steps and stress out of the averages)",
	dayUnworn:  " (the watch not worn: steps and stress out of the averages)",
	stepsSoFar: "%s steps so far", steps: "%s steps", stressAvg: "average stress %s", loadDay: "load %s",
	at: "at", avgHr: "avg HR",
	dayFooter: "_Zepp's data read with ZeppBridge; what does not appear was not measured._",
}

type stat struct {
	Avg float64 `json:"avg"`
	Min float64 `json:"min"`
	Max float64 `json:"max"`
	N   int     `json:"days"`
	sd  float64
}

func statOf(vs []float64) *stat {
	if len(vs) == 0 {
		return nil
	}
	s := &stat{Min: vs[0], Max: vs[0], N: len(vs)}
	sum := 0.0
	for _, v := range vs {
		sum += v
		s.Min, s.Max = math.Min(s.Min, v), math.Max(s.Max, v)
	}
	s.Avg = sum / float64(len(vs))
	for _, v := range vs {
		s.sd += (v - s.Avg) * (v - s.Avg)
	}
	s.sd = math.Sqrt(s.sd / float64(len(vs)))
	return s
}

type period struct {
	id, title   string
	by          string
	start, end  time.Time // the first and the last day
	complete    bool
	days, total int // the days so far, the days in all
	records     []*dayRecord
	stats       map[string]*stat
	counted     int // the days whose activity counts
	partials    int // the days over but worn too little
	load        float64
	workouts    []ctxWorkout
}

// PeriodOptions are the node's settings.
type PeriodOptions struct {
	By           string
	Count        int
	Lang         string
	SkipEmpty    bool    // leave out the periods with no measured day
	MinWornHours float64 // a day worn less is partial; default 12
}

func periodStart(by string, t time.Time) time.Time {
	switch by {
	case "month":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	case "day":
		return t
	}
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)) // Monday
}

func periodNext(by string, start time.Time) time.Time {
	switch by {
	case "month":
		return start.AddDate(0, 1, 0)
	case "day":
		return start.AddDate(0, 0, 1)
	}
	return start.AddDate(0, 0, 7)
}

func periodPrev(by string, start time.Time) time.Time {
	switch by {
	case "month":
		return start.AddDate(0, -1, 0)
	case "day":
		return start.AddDate(0, 0, -1)
	}
	return start.AddDate(0, 0, -7)
}

func periodID(by string, start time.Time) string {
	switch by {
	case "month":
		return start.Format("2006-01")
	case "day":
		return start.Format(time.DateOnly)
	}
	y, wk := start.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, wk)
}

func daysBetween(a, b time.Time) int { return int(math.Round(b.Sub(a).Hours() / 24)) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// signed writes a difference with its sign; minutes as hours and minutes.
func (w dayWords) signed(d float64, m periodMetric) string {
	r := math.Round(d)
	if m.digits > 0 {
		r = round1(d)
	}
	switch {
	case r == 0:
		return "±0"
	case m.minutes || m.isClock:
		s := hm(math.Abs(r))
		if r < 0 {
			return "−" + s
		}
		return "+" + s
	case r < 0:
		return "−" + w.num(-r, m.digits) + m.unit
	}
	return "+" + w.num(r, m.digits) + m.unit
}

func clockText(v float64, offset int) string {
	m := (int(math.Round(v)) + offset) % (24 * 60)
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func (w dayWords) metricValue(v float64, m periodMetric) string {
	switch {
	case m.minutes:
		return hm(v)
	case m.isClock:
		return clockText(v, m.clock)
	case m.digits > 0:
		return w.num(round1(v), m.digits)
	}
	return w.num(math.Round(v), 0) + m.unit
}

func (pw periodWords) periodTitle(w dayWords, by string, start, end time.Time) string {
	switch by {
	case "month":
		m := w.months[start.Month()-1]
		return strings.ToUpper(m[:1]) + m[1:] + fmt.Sprintf(" %d", start.Year())
	case "day":
		wd := pw.weekdays[start.Weekday()]
		return strings.ToUpper(wd[:1]) + wd[1:] + " " + w.date(start) + fmt.Sprintf(" %d", start.Year())
	}
	_, wk := start.ISOWeek()
	day := func(t time.Time) string { return fmt.Sprintf("%d %s", t.Day(), pw.short[t.Month()-1]) }
	span := day(start) + " – " + day(end) + fmt.Sprintf(" %d", end.Year())
	if start.Year() != end.Year() {
		span = day(start) + fmt.Sprintf(" %d", start.Year()) + " – " + day(end) + fmt.Sprintf(" %d", end.Year())
	}
	return fmt.Sprintf(pw.week, wk, span)
}

// Periods gives the periods that end with the current one.
func (p *Plugin) Periods(ctx context.Context, o PeriodOptions, now time.Time) (map[string]any, error) {
	w, pw := dayIt, periodIt
	switch o.Lang {
	case "", "it":
	case "en":
		w, pw = dayEn, periodEn
	default:
		return nil, fmt.Errorf("lang %q: it or en", o.Lang)
	}
	by := o.By
	if by == "" {
		by = "week"
	}
	if by != "day" && by != "week" && by != "month" {
		return nil, fmt.Errorf("by %q: day, week or month", by)
	}
	count := o.Count
	if count == 0 {
		count = 1
	}
	if count < 1 || count > contextDays {
		return nil, fmt.Errorf("count: 1 to %d periods", contextDays)
	}
	minWorn := o.MinWornHours
	if minWorn == 0 {
		minWorn = defaultMinWorn
	}
	if minWorn < 1 || minWorn > 24 {
		return nil, errors.New("min_worn_hours: 1 to 24")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, -(contextDays - 1)) // the training context's first day

	// The periods asked for, the most recent last; those that start before
	// the context's first day are left out. One more before them, when it
	// fits, gives the first one its differences (a day has none).
	starts := []time.Time{periodStart(by, today)}
	for len(starts) < count {
		starts = append([]time.Time{periodPrev(by, starts[0])}, starts...)
	}
	var leftOut []string
	for len(starts) > 0 && starts[0].Before(first) {
		leftOut = append(leftOut, periodID(by, starts[0]))
		starts = starts[1:]
	}
	if len(starts) == 0 {
		return nil, errors.New("count: no period starts in the last 90 days")
	}
	asked := len(starts)
	if prev := periodPrev(by, starts[0]); !prev.Before(first) && by != "day" {
		starts = append([]time.Time{prev}, starts...)
	}

	data, err := p.loadDays(ctx, starts[0], today, minWorn)
	if err != nil {
		return nil, err
	}
	all := make([]*period, len(starts))
	for i, s := range starts {
		end := periodNext(by, s).AddDate(0, 0, -1)
		pd := &period{id: periodID(by, s), by: by, start: s, end: end, complete: end.Before(today),
			total: daysBetween(s, end) + 1, stats: map[string]*stat{}}
		last := end
		if !pd.complete {
			last = today
		}
		pd.days = daysBetween(s, last) + 1
		pd.title = pw.periodTitle(w, by, s, end)
		for d := s; !d.After(last); d = d.AddDate(0, 0, 1) {
			if r := data.days[d.Format(time.DateOnly)]; r != nil {
				pd.records = append(pd.records, r)
			}
		}
		pd.aggregate(minWorn * 60)
		all[i] = pd
	}

	out := []map[string]any{}
	var empty []string
	for i := len(all) - asked; i < len(all); i++ {
		pd := all[i]
		isEmpty := true
		for _, r := range pd.records {
			if !r.empty() {
				isEmpty = false
			}
		}
		if o.SkipEmpty && isEmpty {
			empty = append(empty, pd.id)
			continue
		}
		if by == "day" {
			out = append(out, pd.renderDay(w, pw, data, minWorn))
			continue
		}
		var prev *period
		if i > 0 {
			prev = all[i-1]
		}
		out = append(out, pd.render(w, pw, prev, minWorn))
	}
	res := map[string]any{"by": by, "periods": out}
	if len(leftOut) > 0 {
		res["left_out"] = leftOut
	}
	if len(empty) > 0 {
		res["empty"] = empty
	}
	return res, nil
}

// aggregate computes a period's statistics from its days.
func (pd *period) aggregate(minWorn float64) {
	for _, m := range periodMetrics {
		var vs []float64
		for _, r := range pd.records {
			if m.activity && !r.counts(minWorn) {
				continue
			}
			if v := m.value(r); v != nil {
				vs = append(vs, *v)
			}
		}
		if s := statOf(vs); s != nil {
			pd.stats[m.key] = s
		}
	}
	for _, r := range pd.records {
		if r.counts(minWorn) {
			pd.counted++
		} else if r.partial(minWorn) {
			pd.partials++
		}
		if r.complete && r.row.TrainingLoad != nil {
			pd.load += *r.row.TrainingLoad
		}
		pd.workouts = append(pd.workouts, r.workouts...)
	}
}

func workoutMinutes(wk ctxWorkout) float64 {
	secs := wk.ElapsedSeconds
	if wk.MovingSeconds != nil {
		secs = *wk.MovingSeconds
	}
	return secs / 60
}

// workoutsText: "3 (corsa ×2, forza), 2 h 10, 12,3 km; corsa 1 h 30, forza 40 min".
func (w dayWords) workoutsText(wks []ctxWorkout) string {
	type kind struct {
		n       int
		minutes float64
	}
	kinds := map[string]*kind{}
	minutes, km := 0.0, 0.0
	for _, wk := range wks {
		t := w.sport(wk.Type)
		t = strings.ToLower(t[:1]) + t[1:]
		if kinds[t] == nil {
			kinds[t] = &kind{}
		}
		kinds[t].n++
		kinds[t].minutes += workoutMinutes(wk)
		minutes += workoutMinutes(wk)
		if wk.DistanceMeters != nil {
			km += *wk.DistanceMeters / 1000
		}
	}
	names := make([]string, 0, len(kinds))
	for t := range kinds {
		names = append(names, t)
	}
	sort.Strings(names)
	var counts, per []string
	for _, t := range names {
		c := t
		if kinds[t].n > 1 {
			c += fmt.Sprintf(" ×%d", kinds[t].n)
		}
		counts = append(counts, c)
		if kinds[t].minutes > 0 {
			per = append(per, t+" "+hm(kinds[t].minutes))
		}
	}
	s := fmt.Sprintf("%d (%s)", len(wks), strings.Join(counts, ", "))
	if minutes > 0 {
		s += ", " + hm(minutes)
	}
	if km > 0 {
		s += ", " + w.num(km, 1) + " km"
	}
	if len(kinds) > 1 && len(per) > 0 {
		s += "; " + strings.Join(per, ", ")
	}
	return s
}

// render gives a week's or a month's fields, text and values.
func (pd *period) render(w dayWords, pw periodWords, prev *period, minWorn float64) map[string]any {
	fm := map[string]any{"id": pd.id, "title": pd.title, "start": pd.start.Format(time.DateOnly),
		"end": pd.end.Format(time.DateOnly), "complete": pd.complete, "days": pd.days,
		"active_days": pd.counted, "partial_days": pd.partials}
	if s := pd.stats["sleepMinutes"]; s != nil {
		fm["nights"] = s.N
	}
	for _, m := range periodMetrics {
		s := pd.stats[m.key]
		if s == nil {
			continue
		}
		switch {
		case m.isClock:
			fm[m.field] = clockText(s.Avg, m.clock)
			if s.N > 1 {
				fm[strings.TrimSuffix(m.field, "_time")+"_spread"] = math.Round(s.sd)
			}
		case m.digits > 0:
			fm[m.field] = round1(s.Avg)
		default:
			fm[m.field] = math.Round(s.Avg)
		}
		if m.minMax {
			fm[m.field+"_min"], fm[m.field+"_max"] = math.Round(s.Min), math.Round(s.Max)
		}
	}
	if pd.load > 0 {
		fm["load"] = math.Round(pd.load)
	}
	fm["workouts"] = len(pd.workouts)
	if len(pd.workouts) > 0 {
		minutes := 0.0
		for _, wk := range pd.workouts {
			minutes += workoutMinutes(wk)
		}
		if minutes > 0 {
			fm["workout_min"] = math.Round(minutes)
		}
	}

	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", pd.title)
	if pd.complete {
		fmt.Fprintf(&md, pw.done+"\n\n", pd.total)
	} else {
		fmt.Fprintf(&md, pw.current+"\n\n", pd.days, pd.total)
	}
	prevLabel := pw.prevWeek
	if pd.by == "month" {
		prevLabel = pw.prevMonth
	}
	fmt.Fprintf(&md, pw.table, prevLabel)
	deltas := map[string]float64{}
	for _, m := range periodMetrics {
		s := pd.stats[m.key]
		row := []string{pw.labels[m.key], "—", "—", "—", "0", "—"}
		if s != nil {
			row[1], row[2], row[3] = w.metricValue(s.Avg, m), w.metricValue(s.Min, m), w.metricValue(s.Max, m)
			row[4] = fmt.Sprint(s.N)
			if prev != nil && prev.stats[m.key] != nil {
				d := s.Avg - prev.stats[m.key].Avg
				deltas[m.key] = d
				row[5] = w.signed(d, m)
			}
		}
		md.WriteString("| " + strings.Join(row, " | ") + " |\n")
	}
	md.WriteString("\n")
	partial := ""
	switch {
	case pd.partials == 1:
		partial = pw.partial1
	case pd.partials > 1:
		partial = fmt.Sprintf(pw.partialN, pd.partials)
	}
	over := 0
	for _, r := range pd.records {
		if r.complete {
			over++
		}
	}
	if pd.counted > 0 {
		fmt.Fprintf(&md, "- "+pw.counted+"\n", int(minWorn), pd.counted, over, partial)
	} else {
		fmt.Fprintf(&md, "- "+pw.countedNone+"\n", int(minWorn), partial)
	}
	var reg []string
	if s := pd.stats["bedtime"]; s != nil && s.N > 1 {
		reg = append(reg, fmt.Sprintf(pw.regularBed, hm(s.sd)))
	}
	if s := pd.stats["wakeTime"]; s != nil && s.N > 1 {
		reg = append(reg, fmt.Sprintf(pw.regularWake, hm(s.sd)))
	}
	if len(reg) > 0 {
		fmt.Fprintf(&md, "- "+pw.regular+"\n", strings.Join(reg, ", "))
	}
	if pd.load > 0 {
		fmt.Fprintf(&md, "- "+pw.load+"\n", w.num(math.Round(pd.load), 0))
	}
	if len(pd.workouts) == 0 {
		fmt.Fprintf(&md, "- "+pw.workouts+"\n", pw.none)
	} else {
		fmt.Fprintf(&md, "- "+pw.workouts+"\n", w.workoutsText(pd.workouts))
	}
	md.WriteString("\n" + pw.footer + "\n")

	out := map[string]any{"id": pd.id, "title": pd.title, "start": fm["start"], "end": fm["end"],
		"complete": pd.complete, "frontmatter": fm, "markdown": md.String(), "values": pd.stats}
	if len(deltas) > 0 {
		out["differences"] = deltas
	}
	return out
}

// vsBase writes a value against the user's baseline, or says it is still
// being built, with the days of readings it rests on.
func (pw periodWords) vsBase(w dayWords, v float64, base *float64, b baseline) string {
	days := ""
	switch {
	case b.ReadingDays == 1:
		days = pw.baseDay1
	case b.ReadingDays > 1:
		days = fmt.Sprintf(pw.baseDays, b.ReadingDays)
	}
	if base == nil {
		if days != "" {
			return pw.baseNone + ": " + days
		}
		return pw.baseNone
	}
	d := math.Round(v - *base)
	diff := "±0"
	if d > 0 {
		diff = "+" + w.num(d, 0)
	} else if d < 0 {
		diff = "−" + w.num(-d, 0)
	}
	s := fmt.Sprintf(pw.base, w.num(math.Round(*base), 0), diff)
	if days != "" {
		s += ", " + days
	}
	return s
}

// renderDay gives a day's fields and text.
func (pd *period) renderDay(w dayWords, pw periodWords, data *dayData, minWorn float64) map[string]any {
	r := pd.records[0]
	row := r.row
	loc := r.date.Location()
	fm := map[string]any{"id": pd.id, "title": pd.title, "date": pd.id, "complete": r.complete,
		"night": row.SleepMinutes != nil}
	set := func(k string, v *float64, digits int) {
		if v == nil {
			return
		}
		if digits > 0 {
			fm[k] = round1(*v)
		} else {
			fm[k] = math.Round(*v)
		}
	}
	for _, m := range periodMetrics {
		if !m.isClock {
			set(m.field, m.value(r), m.digits)
		}
	}
	if r.night != nil {
		fm["bedtime"] = r.night.start.In(loc).Format("15:04")
		fm["wake_time"] = r.night.end.In(loc).Format("15:04")
	}
	set("rhr_base", row.RhrBaseline, 0)
	set("hrv_base", row.HrvBaseline, 0)
	set("worn_min", r.wornMin, 0)
	if r.complete {
		fm["partial"] = r.partial(minWorn * 60)
	}
	if row.TrainingLoad != nil && *row.TrainingLoad > 0 {
		fm["load"] = math.Round(*row.TrainingLoad)
	}
	fm["workouts"] = len(r.workouts)
	if len(r.workouts) > 0 {
		minutes := 0.0
		for _, wk := range r.workouts {
			minutes += workoutMinutes(wk)
		}
		if minutes > 0 {
			fm["workout_min"] = math.Round(minutes)
		}
	}

	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", pd.title)
	// The night that ended this morning.
	switch {
	case row.SleepMinutes == nil && r.complete:
		md.WriteString("- " + pw.nightNone + "\n")
	case row.SleepMinutes == nil:
		md.WriteString("- " + pw.nightNoneYet + "\n")
	default:
		sleep := row.SleepMinutes
		head := hm(*sleep)
		if r.night != nil {
			head = fmt.Sprintf(pw.slept, hm(*sleep), r.night.start.In(loc).Format("15:04"), r.night.end.In(loc).Format("15:04"))
		}
		parts := []string{head}
		if row.SleepScore != nil {
			parts = append(parts, fmt.Sprintf(pw.score, w.num(*row.SleepScore, 0)))
		}
		var st []string
		if row.DeepMinutes != nil && row.RemMinutes != nil {
			st = append(st, fmt.Sprintf(pw.stages, hm(*row.DeepMinutes), hm(*row.RemMinutes)))
		}
		if r.night != nil && r.night.awakeMin != nil {
			st = append(st, fmt.Sprintf(pw.awake, hm(*r.night.awakeMin)))
		}
		if r.night != nil && r.night.wakeCount != nil {
			if *r.night.wakeCount == 1 {
				st = append(st, pw.wake1)
			} else {
				st = append(st, fmt.Sprintf(pw.wakes, w.num(*r.night.wakeCount, 0)))
			}
		}
		text := strings.Join(parts, ", ")
		if len(st) > 0 {
			text += "; " + strings.Join(st, ", ")
		}
		fmt.Fprintf(&md, "- "+pw.night+"\n", text)
	}
	var vitals []string
	if row.Readiness != nil {
		vitals = append(vitals, fmt.Sprintf("**%s** %s", pw.labels["readiness"], w.num(*row.Readiness, 0)))
	}
	if row.RestingHr != nil {
		vitals = append(vitals, fmt.Sprintf("**%s** %s bpm (%s)", pw.labels["restingHr"], w.num(*row.RestingHr, 0),
			pw.vsBase(w, *row.RestingHr, row.RhrBaseline, data.baselines["resting_hr"])))
	}
	if row.SleepHrv != nil {
		vitals = append(vitals, fmt.Sprintf("**%s** %s ms (%s)", pw.labels["sleepHrv"], w.num(*row.SleepHrv, 0),
			pw.vsBase(w, *row.SleepHrv, row.HrvBaseline, data.baselines["sleep_hrv"])))
	}
	if len(vitals) > 0 {
		md.WriteString("- " + strings.Join(vitals, " · ") + ".\n")
	}
	// The day's activity.
	var act []string
	if s := row.Steps; s != nil {
		if r.complete {
			act = append(act, fmt.Sprintf(pw.steps, w.num(*s, 0)))
		} else {
			act = append(act, fmt.Sprintf(pw.stepsSoFar, w.num(*s, 0)))
		}
	}
	if row.Stress != nil && r.complete {
		act = append(act, fmt.Sprintf(pw.stressAvg, w.num(*row.Stress, 0)))
	}
	if row.TrainingLoad != nil && *row.TrainingLoad > 0 {
		act = append(act, fmt.Sprintf(pw.loadDay, w.num(math.Round(*row.TrainingLoad), 0)))
	}
	how := ""
	switch {
	case !r.complete:
		how = pw.dayCurrent
	case r.wornMin == nil:
		how = pw.dayUnworn
	case r.partial(minWorn * 60):
		how = fmt.Sprintf(pw.dayPartial, hm(*r.wornMin), int(minWorn))
	default:
		how = fmt.Sprintf(pw.dayWorn, hm(*r.wornMin))
	}
	if len(act) > 0 || r.complete {
		text := strings.Join(act, ", ")
		if text == "" {
			text = "—"
		}
		fmt.Fprintf(&md, "- "+pw.dayLine+"\n", how, text)
	}
	if len(r.workouts) == 0 {
		fmt.Fprintf(&md, "- "+pw.workouts+"\n", pw.none)
	} else {
		wks := append([]ctxWorkout(nil), r.workouts...)
		sort.Slice(wks, func(i, j int) bool { return wks[i].StartTime < wks[j].StartTime })
		var items []string
		for _, wk := range wks {
			parts := []string{w.sport(wk.Type)}
			if t, err := time.Parse(time.RFC3339, wk.StartTime); err == nil {
				parts[0] += " " + pw.at + " " + t.In(loc).Format("15:04")
			}
			if m := workoutMinutes(wk); m > 0 {
				parts = append(parts, hm(m))
			}
			if wk.DistanceMeters != nil && *wk.DistanceMeters > 0 {
				parts = append(parts, w.num(*wk.DistanceMeters/1000, 2)+" km")
			}
			if wk.AvgHr != nil {
				parts = append(parts, pw.avgHr+" "+w.num(*wk.AvgHr, 0))
			}
			items = append(items, strings.Join(parts, ", "))
		}
		fmt.Fprintf(&md, "- "+pw.workouts+"\n", strings.Join(items, "; "))
	}
	md.WriteString("\n" + pw.dayFooter + "\n")
	return map[string]any{"id": pd.id, "title": pd.title, "start": pd.id, "end": pd.id, "complete": r.complete,
		"frontmatter": fm, "markdown": md.String()}
}
