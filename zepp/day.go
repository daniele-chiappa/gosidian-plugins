package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The node zepp.day: a day's note of the watch, in Italian or English, for
// a diary: the night that ended that morning (a night belongs to the day
// the user woke up) and the day before, its steps, stress, load and
// workouts. A value the watch did not measure is not written, never 0.

type ctxDay struct {
	Date         string   `json:"date"`
	Readiness    *float64 `json:"readiness"`
	RestingHr    *float64 `json:"restingHr"`
	RhrBaseline  *float64 `json:"rhrBaseline"`
	SleepHrv     *float64 `json:"sleepHrv"`
	HrvBaseline  *float64 `json:"hrvBaseline"`
	Stress       *float64 `json:"stress"`
	TrainingLoad *float64 `json:"trainingLoad"`
	Steps        *float64 `json:"steps"`
	SleepMinutes *float64 `json:"sleepMinutes"`
	SleepScore   *float64 `json:"sleepScore"`
	DeepMinutes  *float64 `json:"deepMinutes"`
	RemMinutes   *float64 `json:"remMinutes"`
	NapMinutes   *float64 `json:"napMinutes"`
}

type ctxWorkout struct {
	Type           string   `json:"type"`
	Date           string   `json:"date"`
	StartTime      string   `json:"startTime"`
	ElapsedSeconds float64  `json:"elapsedSeconds"`
	MovingSeconds  *float64 `json:"movingSeconds"`
	DistanceMeters *float64 `json:"distanceMeters"`
	AvgHr          *float64 `json:"avgHr"`
	TrainingLoad   *float64 `json:"trainingLoad"`
}

type dayWords struct {
	heading, night, nightNone, slept, score, stages, readiness, rhr, hrv, base, below, above, atBase string
	yesterday, yesterdayNone, steps, stress, load, workouts, workoutsNone, at, avgHr, footer         string
	months                                                                                           [12]string
	sports                                                                                           map[string]string
	decimal                                                                                          string
}

var dayIt = dayWords{
	heading: "Dati dell'orologio", night: "Notte", nightNone: "non rilevata", slept: "di sonno", score: "punteggio",
	stages: "profondo %s, REM %s", readiness: "Prontezza", rhr: "FC a riposo", hrv: "HRV notturna",
	base: "base", below: "%s sotto la tua base di %s", above: "%s sopra la tua base di %s", atBase: "come la tua base",
	yesterday: "Ieri", yesterdayNone: "nessun dato", steps: "passi", stress: "stress medio", load: "carico",
	workouts: "Allenamenti di ieri", workoutsNone: "nessuno", at: "alle", avgHr: "FC media",
	footer:  "_Dati di Zepp letti con ZeppBridge; ciò che non compare non è stato rilevato._",
	months:  [12]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"},
	decimal: ",",
	sports: map[string]string{"run": "Corsa", "trail_running": "Trail running", "treadmill": "Tapis roulant", "walking": "Camminata",
		"indoor_walking": "Camminata al chiuso", "hiking": "Escursione", "ride": "Bici", "indoor_cycling": "Bici al chiuso",
		"pool_swimming": "Nuoto in piscina", "open_water_swimming": "Nuoto in acque libere", "strength": "Forza", "core_training": "Core",
		"free_training": "Allenamento libero", "hiit": "HIIT", "stretching": "Stretching", "pilates": "Pilates", "yoga": "Yoga",
		"elliptical": "Ellittica", "rowing": "Vogatore"},
}

var dayEn = dayWords{
	heading: "Watch data", night: "Night", nightNone: "not measured", slept: "of sleep", score: "score",
	stages: "deep %s, REM %s", readiness: "Readiness", rhr: "Resting HR", hrv: "Night HRV",
	base: "baseline", below: "%s below your baseline of %s", above: "%s above your baseline of %s", atBase: "at your baseline",
	yesterday: "Yesterday", yesterdayNone: "no data", steps: "steps", stress: "average stress", load: "load",
	workouts: "Yesterday's workouts", workoutsNone: "none", at: "at", avgHr: "avg HR",
	footer:  "_Zepp's data read with ZeppBridge; what does not appear was not measured._",
	months:  [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	decimal: ".",
	sports: map[string]string{"run": "Outdoor running", "trail_running": "Trail running", "treadmill": "Treadmill", "walking": "Walking",
		"indoor_walking": "Indoor walking", "hiking": "Hiking", "ride": "Outdoor cycling", "indoor_cycling": "Indoor cycling",
		"pool_swimming": "Pool swimming", "open_water_swimming": "Open water swimming", "strength": "Strength training",
		"core_training": "Core training", "free_training": "Free training", "hiit": "HIIT", "stretching": "Stretching",
		"pilates": "Pilates", "yoga": "Yoga", "elliptical": "Elliptical", "rowing": "Rowing machine"},
}

func (w dayWords) date(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), w.months[t.Month()-1])
}

func hm(minutes float64) string {
	m := int(math.Round(minutes))
	if m >= 60 {
		return fmt.Sprintf("%d h %02d", m/60, m%60)
	}
	return fmt.Sprintf("%d min", m)
}

func (w dayWords) num(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if w.decimal == "," {
		s = strings.Replace(s, ".", ",", 1)
	}
	// Thousands, for steps: 12345 → 12.345 or 12,345.
	if digits == 0 && (v >= 10000 || v <= -10000) {
		sep := ","
		if w.decimal == "," {
			sep = "."
		}
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")
		var b strings.Builder
		for i, r := range s {
			if i > 0 && (len(s)-i)%3 == 0 {
				b.WriteString(sep)
			}
			b.WriteRune(r)
		}
		s = b.String()
		if neg {
			s = "-" + s
		}
	}
	return s
}

func (w dayWords) sport(t string) string {
	if s, ok := w.sports[t]; ok {
		return s
	}
	s := strings.ReplaceAll(t, "_", " ")
	if s == "" {
		return "?"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// vsBase writes a value against its baseline.
func (w dayWords) vsBase(v, base float64, unit string) string {
	d := math.Round(v - base)
	switch {
	case d < 0:
		return fmt.Sprintf(w.below, w.num(-d, 0), w.num(base, 0)+unit)
	case d > 0:
		return fmt.Sprintf(w.above, w.num(d, 0), w.num(base, 0)+unit)
	}
	return w.atBase
}

// DayOptions are the node's settings.
type DayOptions struct {
	Date    string
	Lang    string
	Heading string
	Level   int
}

// Day writes a day's note of the watch.
func (p *Plugin) Day(ctx context.Context, o DayOptions, now time.Time) (map[string]any, error) {
	w := dayIt
	switch o.Lang {
	case "", "it":
	case "en":
		w = dayEn
	default:
		return nil, fmt.Errorf("lang %q: it or en", o.Lang)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	date := today
	if o.Date != "" {
		d, err := time.ParseInLocation("2006-01-02", o.Date, now.Location())
		if err != nil {
			return nil, fmt.Errorf("date %q: YYYY-MM-DD", o.Date)
		}
		date = d
	}
	back := int(today.Sub(date).Hours()/24+0.5) + 2 // the day, the day before, today included
	if date.After(today) || back > 90 {
		return nil, errors.New("date: a day of the last 88, not one to come")
	}
	level := o.Level
	if level == 0 {
		level = 2
	}
	if level < 1 || level > 6 {
		return nil, errors.New("level: a heading's level, 1 to 6")
	}
	heading := strings.TrimSpace(o.Heading)
	if heading == "" {
		heading = w.heading
	}
	if strings.ContainsAny(heading, "\n\r") || len(heading) > 120 {
		return nil, errors.New("heading: one line, at most 120 characters")
	}
	raw, err := p.readLibrary(ctx, "get_training_context", map[string]any{"days": back})
	if err != nil {
		return nil, err
	}
	if err := p.contextWorn(ctx, raw, defaultMinWorn, now); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(raw)
	var c struct {
		Days     []ctxDay     `json:"days"`
		Workouts []ctxWorkout `json:"workouts"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("ZeppBridge's training context: %w", err)
	}
	key, prevKey := date.Format("2006-01-02"), date.AddDate(0, 0, -1).Format("2006-01-02")
	var night, prev *ctxDay
	for i := range c.Days {
		switch c.Days[i].Date {
		case key:
			night = &c.Days[i]
		case prevKey:
			prev = &c.Days[i]
		}
	}
	var workouts []ctxWorkout
	for _, wk := range c.Workouts {
		if wk.Date == prevKey {
			workouts = append(workouts, wk)
		}
	}
	sort.Slice(workouts, func(i, j int) bool { return workouts[i].StartTime < workouts[j].StartTime })

	var md strings.Builder
	fmt.Fprintf(&md, "%s %s\n\n", strings.Repeat("#", level), heading)
	// The night: the sleep that ended this morning, readiness, resting HR
	// and HRV against the user's own baselines.
	sleep := w.nightNone
	if night != nil && night.SleepMinutes != nil {
		sleep = hm(*night.SleepMinutes) + " " + w.slept
		if night.SleepScore != nil {
			sleep += ", " + w.score + " " + w.num(*night.SleepScore, 0)
		}
		if night.DeepMinutes != nil && night.RemMinutes != nil {
			sleep += "; " + fmt.Sprintf(w.stages, hm(*night.DeepMinutes), hm(*night.RemMinutes))
		}
	}
	fmt.Fprintf(&md, "- **%s** (%s): %s.\n", w.night, w.date(date), sleep)
	var vitals []string
	if night != nil {
		if night.Readiness != nil {
			vitals = append(vitals, fmt.Sprintf("**%s** %s", w.readiness, w.num(*night.Readiness, 0)))
		}
		if night.RestingHr != nil {
			s := fmt.Sprintf("**%s** %s bpm", w.rhr, w.num(*night.RestingHr, 0))
			if night.RhrBaseline != nil {
				s += " (" + w.vsBase(*night.RestingHr, *night.RhrBaseline, "") + ")"
			}
			vitals = append(vitals, s)
		}
		if night.SleepHrv != nil {
			s := fmt.Sprintf("**%s** %s ms", w.hrv, w.num(*night.SleepHrv, 0))
			if night.HrvBaseline != nil {
				s += " (" + w.vsBase(*night.SleepHrv, *night.HrvBaseline, "") + ")"
			}
			vitals = append(vitals, s)
		}
	}
	if len(vitals) > 0 {
		fmt.Fprintf(&md, "- %s.\n", strings.Join(vitals, " · "))
	}
	// The day before: steps, stress, load, workouts.
	var day []string
	if prev != nil {
		if prev.Steps != nil {
			day = append(day, w.num(*prev.Steps, 0)+" "+w.steps)
		}
		if prev.Stress != nil {
			day = append(day, w.stress+" "+w.num(*prev.Stress, 0))
		}
		if prev.TrainingLoad != nil {
			day = append(day, w.load+" "+w.num(*prev.TrainingLoad, 0))
		}
	}
	prevDate := date.AddDate(0, 0, -1)
	if len(day) > 0 {
		fmt.Fprintf(&md, "- **%s** (%s): %s.\n", w.yesterday, w.date(prevDate), strings.Join(day, ", "))
	} else {
		fmt.Fprintf(&md, "- **%s** (%s): %s.\n", w.yesterday, w.date(prevDate), w.yesterdayNone)
	}
	if len(workouts) == 0 {
		fmt.Fprintf(&md, "- **%s**: %s.\n", w.workouts, w.workoutsNone)
	} else {
		var items []string
		for _, wk := range workouts {
			parts := []string{w.sport(wk.Type)}
			if t, err := time.Parse(time.RFC3339, wk.StartTime); err == nil {
				parts[0] += " " + w.at + " " + t.In(now.Location()).Format("15:04")
			}
			secs := wk.ElapsedSeconds
			if wk.MovingSeconds != nil {
				secs = *wk.MovingSeconds
			}
			if secs > 0 {
				parts = append(parts, hm(secs/60))
			}
			if wk.DistanceMeters != nil && *wk.DistanceMeters > 0 {
				parts = append(parts, w.num(*wk.DistanceMeters/1000, 2)+" km")
			}
			if wk.AvgHr != nil {
				parts = append(parts, w.avgHr+" "+w.num(*wk.AvgHr, 0))
			}
			items = append(items, strings.Join(parts, ", "))
		}
		fmt.Fprintf(&md, "- **%s**: %s.\n", w.workouts, strings.Join(items, "; "))
	}
	md.WriteString("\n" + w.footer + "\n")
	out := map[string]any{"date": key, "markdown": md.String(), "workouts": workouts}
	if night != nil {
		out["night"] = night
	}
	if prev != nil {
		out["yesterday"] = prev
	}
	return out, nil
}
