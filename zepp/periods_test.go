package main

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The fake library, in Rome: 27 November (a night, 20 hours worn), 1
// December (a night, 16 hours worn), 3 December (no night, a nap, 5 hours
// worn, a swim: a partial day), 4 December, today (a night, worn since
// midnight); 30 November and 2 December have nothing.

func periodsPlugin(t *testing.T) (*Plugin, time.Time) {
	t.Helper()
	env := testEnv(t)
	p := testPlugin(t, env)
	if err := os.WriteFile(env["ZEPPBRIDGE_DATA_DIR"]+"/zepp.db", []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	rome, _ := time.LoadLocation("Europe/Rome")
	return p, time.Date(2026, 12, 4, 7, 30, 0, 0, rome) // a Friday
}

func TestPeriods(t *testing.T) {
	p, now := periodsPlugin(t)
	ctx := context.Background()

	// The current week: the nights of all its days, steps and stress only
	// of the days over and worn 12 hours, the differences from the week
	// before (27 November).
	out, err := p.Periods(ctx, PeriodOptions{}, now)
	if err != nil {
		t.Fatal(err)
	}
	ps := out["periods"].([]map[string]any)
	if out["by"] != "week" || len(ps) != 1 || out["left_out"] != nil {
		t.Fatalf("periods %v", out)
	}
	fm := ps[0]["frontmatter"].(map[string]any)
	want := map[string]any{"id": "2026-W49", "title": "Settimana 49 · 30 nov – 6 dic 2026", "start": "2026-11-30",
		"end": "2026-12-06", "complete": false, "days": 5, "active_days": 1, "partial_days": 3, "nights": 2,
		"sleep_min": 459.0, "sleep_score": 84.0, "deep_min": 85.0, "rem_min": 135.0, "awake_min": 8.0, "wake_count": 3.0,
		"bedtime": "22:52", "bedtime_spread": 38.0, "wake_time": "06:31", "wake_spread": 1.0,
		"readiness": 83.0, "readiness_min": 70.0, "readiness_max": 96.0,
		"resting_hr": 60.0, "resting_hr_min": 58.0, "resting_hr_max": 62.0, "hrv": 70.0, "hrv_min": 60.0, "hrv_max": 79.0,
		"steps": 5000.0, "stress": 35.0, "load": 42.0, "workouts": 1, "workout_min": 45.0}
	if !reflect.DeepEqual(fm, want) {
		t.Errorf("fields\n%v\nwant\n%v", fm, want)
	}
	md := ps[0]["markdown"].(string)
	for _, s := range []string{
		"# Settimana 49 · 30 nov – 6 dic 2026\n\nIn corso: 5 giorni su 7.\n",
		"| | Media | Min | Max | Giorni | Δ sulla settimana prima |\n",
		"| Sonno | 7 h 39 | 7 h 00 | 8 h 17 | 2 | +9 min |\n",
		"| Sveglio nella notte | 8 min | 5 min | 10 min | 2 | −13 min |\n",
		"| Risvegli | 3,0 | 2,0 | 4,0 | 2 | −3,0 |\n",
		"| Addormentamento | 22:52 | 22:14 | 23:30 | 2 | −1 h 08 |\n",
		"| Risveglio | 06:31 | 06:30 | 06:31 | 2 | −1 h 00 |\n",
		"| FC a riposo | 60 bpm | 58 bpm | 62 bpm | 2 | −1 bpm |\n",
		"| Passi | 5000 | 5000 | 5000 | 1 | −3000 |\n",
		"| Stress | 35 | 35 | 35 | 1 | +5 |\n",
		"- **Passi e stress**: dai giorni chiusi portati almeno 12 ore, 1 su 4, 3 parziali.\n",
		"- **Regolarità**: addormentamento ±38 min, risveglio ±1 min.\n",
		"- **Carico** (totale): 42.\n- **Allenamenti**: 1 (nuoto in piscina), 45 min, 1,5 km.\n",
	} {
		if !strings.Contains(md, s) {
			t.Errorf("no %q in\n%s", s, md)
		}
	}

	// The days: today's night against the baselines, yesterday partial.
	out, err = p.Periods(ctx, PeriodOptions{By: "day", Count: 2}, now)
	if err != nil {
		t.Fatal(err)
	}
	ps = out["periods"].([]map[string]any)
	if len(ps) != 2 || ps[0]["id"] != "2026-12-03" || ps[1]["id"] != "2026-12-04" {
		t.Fatalf("days %v", out)
	}
	today := ps[1]["frontmatter"].(map[string]any)
	wantToday := map[string]any{"id": "2026-12-04", "title": "Venerdì 4 dicembre 2026", "date": "2026-12-04", "complete": false,
		"night": true, "sleep_min": 497.0, "sleep_score": 93.0, "deep_min": 85.0, "rem_min": 135.0, "awake_min": 5.0,
		"wake_count": 4.0, "bedtime": "22:14", "wake_time": "06:31", "readiness": 96.0, "resting_hr": 58.0, "rhr_base": 60.0,
		"hrv": 79.0, "hrv_base": 70.0, "worn_min": 450.0, "workouts": 0}
	if !reflect.DeepEqual(today, wantToday) {
		t.Errorf("today\n%v\nwant\n%v", today, wantToday)
	}
	md = ps[1]["markdown"].(string)
	wantMd := "# Venerdì 4 dicembre 2026\n\n" +
		"- **Notte**: 8 h 17 di sonno, dalle 22:14 alle 06:31, punteggio 93; profondo 1 h 25, REM 2 h 15, sveglio 5 min, 4 risvegli.\n" +
		"- **Prontezza** 96 · **FC a riposo** 58 bpm (base 60, −2, 12 giorni di misure) · **HRV notturna** 79 ms (base 70, +9, 12 giorni di misure).\n" +
		"- **Allenamenti**: nessuno.\n\n" +
		"_Dati di Zepp letti con ZeppBridge; ciò che non compare non è stato rilevato._\n"
	if md != wantMd {
		t.Errorf("today's text\n%s\nwant\n%s", md, wantMd)
	}
	yesterday := ps[0]["frontmatter"].(map[string]any)
	md = ps[0]["markdown"].(string)
	if yesterday["night"] != false || yesterday["partial"] != true || yesterday["worn_min"] != 300.0 || yesterday["steps"] != 12922.0 ||
		yesterday["load"] != 42.0 || yesterday["bedtime"] != nil ||
		!strings.Contains(md, "- **Notte**: non rilevata.\n") ||
		!strings.Contains(md, "- **Giornata** parziale (al polso 5 h 00, meno di 12 ore: passi e stress fuori dalle medie): 12.922 passi, stress medio 27, carico 42.\n") ||
		!strings.Contains(md, "- **Allenamenti**: Nuoto in piscina alle 18:30, 45 min, 1,50 km, FC media 121.\n") {
		t.Errorf("yesterday %v\n%s", yesterday, md)
	}

	if got := periodIt.vsBase(dayIt, 51, nil, baseline{ReadingDays: 1}); got != "base in costruzione: 1 giorno di misure" {
		t.Errorf("one day of readings: %q", got)
	}

	// A night not synced yet says so.
	out, _ = p.Periods(ctx, PeriodOptions{By: "day", Lang: "en"}, now.AddDate(0, 0, 1))
	md = out["periods"].([]map[string]any)[0]["markdown"].(string)
	if !strings.Contains(md, "# Saturday 5 December 2026\n\n- **Night**: not measured yet.\n") {
		t.Errorf("tomorrow:\n%s", md)
	}

	// The month, in English: the same days, November before it.
	out, err = p.Periods(ctx, PeriodOptions{By: "month", Lang: "en"}, now)
	if err != nil {
		t.Fatal(err)
	}
	m := out["periods"].([]map[string]any)[0]
	md = m["markdown"].(string)
	if m["id"] != "2026-12" || m["title"] != "December 2026" || !strings.Contains(md, "Under way: 4 days of 31.") ||
		!strings.Contains(md, "| Sleep | 7 h 39 | 7 h 00 | 8 h 17 | 2 | +9 min |") || !strings.Contains(md, "Δ on the month before") ||
		!strings.Contains(md, "**Steps and stress**: from the days over and worn at least 12 hours, 1 of 3, 2 partial.") {
		t.Errorf("month %v\n%s", m["id"], md)
	}

	// A week across two years.
	out, _ = p.Periods(ctx, PeriodOptions{Lang: "en"}, time.Date(2026, 12, 29, 9, 0, 0, 0, now.Location()))
	if ps = out["periods"].([]map[string]any); ps[0]["id"] != "2026-W53" || ps[0]["title"] != "Week 53 · 28 Dec 2026 – 3 Jan 2027" {
		t.Errorf("the year's last week: %v %v", ps[0]["id"], ps[0]["title"])
	}

	// A week with nothing: dashes, no fields of values, no zeros.
	out, _ = p.Periods(ctx, PeriodOptions{Count: 3}, now)
	ps = out["periods"].([]map[string]any)
	if len(ps) != 3 || ps[0]["id"] != "2026-W47" || ps[2]["id"] != "2026-W49" {
		t.Fatalf("three weeks: %v", ps)
	}
	fm = ps[0]["frontmatter"].(map[string]any)
	md = ps[0]["markdown"].(string)
	if fm["complete"] != true || fm["days"] != 7 || fm["sleep_min"] != nil || fm["steps"] != nil || fm["workouts"] != 0 ||
		!strings.Contains(md, "Completa: 7 giorni.") || !strings.Contains(md, "| Sonno | — | — | — | 0 | — |") ||
		!strings.Contains(md, "- **Allenamenti**: nessuno.") || strings.Contains(md, "Carico") {
		t.Errorf("an empty week %v\n%s", fm, md)
	}

	// skip_empty leaves out the weeks without a measured day, and says which.
	out, _ = p.Periods(ctx, PeriodOptions{Count: 3, SkipEmpty: true}, now)
	if ps = out["periods"].([]map[string]any); len(ps) != 2 || ps[0]["id"] != "2026-W48" ||
		!reflect.DeepEqual(out["empty"], []string{"2026-W47"}) {
		t.Errorf("skip_empty: %d, first %v, empty %v", len(ps), ps[0]["id"], out["empty"])
	}

	// A lower threshold counts 3 December: its steps go in.
	out, _ = p.Periods(ctx, PeriodOptions{MinWornHours: 4}, now)
	if fm = out["periods"].([]map[string]any)[0]["frontmatter"].(map[string]any); fm["active_days"] != 2 || fm["steps"] != 8961.0 {
		t.Errorf("4 hours: %v", fm)
	}

	// The periods that start more than 90 days ago are left out.
	out, _ = p.Periods(ctx, PeriodOptions{Count: 14}, now)
	if ps = out["periods"].([]map[string]any); len(ps) != 13 || ps[0]["id"] != "2026-W37" ||
		!reflect.DeepEqual(out["left_out"], []string{"2026-W36"}) {
		t.Errorf("14 weeks: %d, first %v, left out %v", len(ps), ps[0]["id"], out["left_out"])
	}
	out, _ = p.Periods(ctx, PeriodOptions{By: "month", Count: 4}, now)
	if ps = out["periods"].([]map[string]any); len(ps) != 3 || ps[0]["id"] != "2026-10" || ps[0]["differences"] != nil ||
		!reflect.DeepEqual(out["left_out"], []string{"2026-09"}) {
		t.Errorf("4 months: %d, first %v, left out %v", len(ps), ps[0]["id"], out["left_out"])
	}

	for _, o := range []PeriodOptions{{By: "year"}, {Count: 91}, {Count: -1}, {Lang: "fr"}, {MinWornHours: 30}} {
		if _, err := p.Periods(ctx, o, now); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

// The nights before many naps are read too: ZeppBridge gives the sessions
// 100 at a time, naps among them.
func TestNightsPastManyNaps(t *testing.T) {
	p, now := periodsPlugin(t)
	if err := os.WriteFile(p.set.DataDir+"/many-naps", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := p.Periods(context.Background(), PeriodOptions{By: "day", Count: 8}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range out["periods"].([]map[string]any) {
		if x["id"] == "2026-11-27" {
			if fm := x["frontmatter"].(map[string]any); fm["bedtime"] != "00:00" || fm["wake_time"] != "07:30" {
				t.Errorf("the night of 27 November: %v", fm)
			}
			return
		}
	}
	t.Errorf("no 27 November in %v", out["periods"])
}

// The minutes worn of the days that are over are cached; a history sync
// forgets them.
func TestWearCache(t *testing.T) {
	p, now := periodsPlugin(t)
	if _, err := p.Periods(context.Background(), PeriodOptions{By: "day", Count: 8}, now); err != nil {
		t.Fatal(err)
	}
	c := p.readWearCache()
	if c.Days["2026-12-01"] != 960 || c.Days["2026-11-27"] != 1200 || c.Days["2026-11-30"] != 0 {
		t.Errorf("cache %v", c.Days)
	}
	if _, ok := c.Days["2026-12-03"]; ok {
		t.Errorf("a day not settled in the cache: %v", c.Days)
	}
	p.dropWearCache()
	if c = p.readWearCache(); len(c.Days) != 0 {
		t.Errorf("after the drop: %v", c.Days)
	}
}

func TestWornMinutes(t *testing.T) {
	at := func(hm ...string) []time.Time {
		var ts []time.Time
		for _, s := range hm {
			x, _ := time.Parse("15:04", s)
			ts = append(ts, x)
		}
		return ts
	}
	for _, c := range []struct {
		ts   []time.Time
		want float64
	}{
		{at("10:00", "10:01", "10:02"), 3},
		{at("10:00", "10:05", "10:10"), 11}, // every five minutes
		{at("10:00", "12:00", "12:01"), 3},  // two hours off the wrist
		{at("12:01", "10:00", "12:00"), 3},  // in any order
	} {
		if got := wornMinutes(c.ts); got != c.want {
			t.Errorf("%v: %v, want %v", c.ts, got, c.want)
		}
	}
}
