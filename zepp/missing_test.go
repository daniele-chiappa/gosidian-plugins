package main

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// zerosPlugin is the fake library with its days of zeros (fakeZeros).
func zerosPlugin(t *testing.T) (*Plugin, time.Time) {
	t.Helper()
	p, now := periodsPlugin(t)
	if err := os.WriteFile(p.set.DataDir+"/zeros", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return p, now
}

// The agents' read, which the app draws too: a 0 nobody measured is null,
// a true one stays.
func TestContextZeros(t *testing.T) {
	p, _ := zerosPlugin(t)
	out, err := p.read(context.Background(), "get_training_context", map[string]any{"days": 14})
	if err != nil {
		t.Fatal(err)
	}
	rows := contextRows(out)
	want := []map[string]any{
		{"date": "2026-11-24", "readiness": nil, "restingHr": nil, "rhrBaseline": nil, "sleepHrv": nil, "hrvBaseline": nil, "steps": nil,
			"stress": nil, "trainingLoad": nil, "sleepMinutes": nil, "sleepScore": nil, "deepMinutes": nil, "remMinutes": nil},
		{"date": "2026-11-25", "steps": 0.0, "stress": 20.0, "trainingLoad": 0.0, "sleepMinutes": 400.0, "sleepScore": nil,
			"deepMinutes": 60.0, "remMinutes": 0.0},
		{"date": "2026-11-26", "steps": nil, "trainingLoad": 12.0},
	}
	if len(rows) != 7 || !reflect.DeepEqual(rows[:3], want) {
		t.Errorf("rows\n%v\nwant\n%v", rows, want)
	}
}

// The day's note leaves out what was not measured, and writes a true 0.
func TestDayZeros(t *testing.T) {
	p, now := zerosPlugin(t)
	ctx := context.Background()
	day := func(date string) (string, map[string]any) {
		out, err := p.Day(ctx, DayOptions{Date: date}, now)
		if err != nil {
			t.Fatal(err)
		}
		return out["markdown"].(string), out
	}
	// The night of the 24th and that day, in a drawer.
	if md, _ := day("2026-11-24"); !strings.Contains(md, "**Notte** (24 novembre): non rilevata.") || strings.Contains(md, "Prontezza") ||
		strings.Contains(md, "bpm") || strings.Contains(md, " ms") {
		t.Errorf("a night of zeros:\n%s", md)
	}
	md, out := day("2026-11-25")
	if !strings.Contains(md, "**Ieri** (24 novembre): nessun dato.") || strings.Contains(md, "passi") || strings.Contains(md, "punteggio") {
		t.Errorf("a day not worn:\n%s", md)
	}
	if y := out["yesterday"].(*ctxDay); y.Steps != nil || y.Stress != nil || y.TrainingLoad != nil {
		t.Errorf("its row %+v", y)
	}
	if md, _ := day("2026-11-26"); !strings.Contains(md, "**Ieri** (25 novembre): 0 passi, stress medio 20, carico 0.") {
		t.Errorf("a true zero:\n%s", md)
	}
	if md, _ := day("2026-11-27"); !strings.Contains(md, "**Ieri** (26 novembre): carico 12.") {
		t.Errorf("a day worn five hours:\n%s", md)
	}
}

// The notes of days and weeks: a field that is missing is not there, and
// an average is of the measured days alone.
func TestPeriodsZeros(t *testing.T) {
	p, now := zerosPlugin(t)
	ctx := context.Background()
	out, err := p.Periods(ctx, PeriodOptions{By: "day", Count: 11}, now)
	if err != nil {
		t.Fatal(err)
	}
	days := map[string]map[string]any{}
	text := map[string]string{}
	for _, x := range out["periods"].([]map[string]any) {
		id := x["id"].(string)
		days[id], text[id] = x["frontmatter"].(map[string]any), x["markdown"].(string)
	}
	want := map[string]any{"id": "2026-11-24", "title": "Martedì 24 novembre 2026", "date": "2026-11-24", "complete": true, "night": false,
		"partial": true, "workouts": 0}
	if got := days["2026-11-24"]; !reflect.DeepEqual(got, want) {
		t.Errorf("a day not worn\n%v\nwant\n%v", got, want)
	}
	if strings.Contains(text["2026-11-24"], "0 passi") || strings.Contains(text["2026-11-24"], "stress medio") {
		t.Errorf("a day not worn:\n%s", text["2026-11-24"])
	}
	if fm := days["2026-11-25"]; fm["steps"] != 0.0 || fm["partial"] != false || fm["sleep_score"] != nil || fm["rem_min"] != 0.0 ||
		!strings.Contains(text["2026-11-25"], "0 passi, stress medio 20") {
		t.Errorf("a true zero %v\n%s", fm, text["2026-11-25"])
	}
	if fm := days["2026-11-26"]; fm["steps"] != nil || fm["load"] != 12.0 || strings.Contains(text["2026-11-26"], "passi,") {
		t.Errorf("a day worn five hours %v\n%s", fm, text["2026-11-26"])
	}

	// skip_empty leaves the day of zeros out.
	out, _ = p.Periods(ctx, PeriodOptions{By: "day", Count: 11, SkipEmpty: true}, now)
	if empty := out["empty"].([]string); len(empty) == 0 || empty[0] != "2026-11-24" {
		t.Errorf("empty %v", empty)
	}

	week := func(minWorn float64) map[string]any {
		out, err := p.Periods(ctx, PeriodOptions{Count: 2, MinWornHours: minWorn}, now)
		if err != nil {
			t.Fatal(err)
		}
		return out["periods"].([]map[string]any)[0]["frontmatter"].(map[string]any)
	}
	// 25 November's true 0 and 27 November's 8000; the zeros of the 24th
	// are in no average.
	if fm := week(0); fm["id"] != "2026-W48" || fm["active_days"] != 2 || fm["steps"] != 4000.0 || fm["stress"] != 25.0 ||
		fm["resting_hr"] != 61.0 || fm["resting_hr_min"] != 61.0 || fm["hrv"] != 70.0 || fm["readiness"] != 80.0 ||
		fm["sleep_score"] != 80.0 || fm["sleep_min"] != 425.0 || fm["nights"] != 2 {
		t.Errorf("the week %v", fm)
	}
	// Five hours are enough for min_worn_hours 4: the 26th's 0 counts.
	if fm := week(4); fm["active_days"] != 3 || fm["steps"] != 2667.0 {
		t.Errorf("the week, 4 hours %v", fm)
	}
}

// The minutes worn are counted for a day with a 0 alone: the others cost
// no read more.
func TestZerosCountTheirDays(t *testing.T) {
	p, now := zerosPlugin(t)
	if _, err := p.Day(context.Background(), DayOptions{Date: "2026-11-26"}, now); err != nil {
		t.Fatal(err)
	}
	if c := p.readWearCache(); !reflect.DeepEqual(c.Days, map[string]float64{"2026-11-24": 0, "2026-11-25": 840, "2026-11-26": 300}) {
		t.Errorf("cache %v", c.Days)
	}
}

func TestWorkoutsWithoutTime(t *testing.T) {
	if got := dayIt.workoutsText([]ctxWorkout{{Type: "run"}}); got != "1 (corsa)" {
		t.Errorf("a workout without its time: %q", got)
	}
}
