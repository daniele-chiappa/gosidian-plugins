package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDay(t *testing.T) {
	env := testEnv(t)
	p := testPlugin(t, env)
	// The fake's library: written as a sync would, so the reads go on.
	if err := os.WriteFile(env["ZEPPBRIDGE_DATA_DIR"]+"/zepp.db", []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	rome, _ := time.LoadLocation("Europe/Rome")
	now := time.Date(2026, 12, 4, 7, 30, 0, 0, rome)
	ctx := context.Background()

	out, err := p.Day(ctx, DayOptions{}, now)
	if err != nil {
		t.Fatal(err)
	}
	md := out["markdown"].(string)
	want := "## Dati dell'orologio\n\n" +
		"- **Notte** (4 dicembre): 8 h 17 di sonno, punteggio 93; profondo 1 h 25, REM 2 h 15.\n" +
		"- **Prontezza** 96 · **FC a riposo** 58 bpm (2 sotto la tua base di 60) · **HRV notturna** 79 ms (9 sopra la tua base di 70).\n" +
		"- **Ieri** (3 dicembre): 12.922 passi, stress medio 27, carico 42.\n" +
		"- **Allenamenti di ieri**: Nuoto in piscina alle 18:30, 45 min, 1,50 km, FC media 121.\n\n" +
		"_Dati di Zepp letti con ZeppBridge; ciò che non compare non è stato rilevato._\n"
	if md != want || out["date"] != "2026-12-04" {
		t.Errorf("markdown:\n%s\nwant:\n%s", md, want)
	}

	out, err = p.Day(ctx, DayOptions{Lang: "en", Heading: "Watch", Level: 3}, now)
	if err != nil {
		t.Fatal(err)
	}
	md = out["markdown"].(string)
	for _, s := range []string{"### Watch\n", "**Night** (4 December): 8 h 17 of sleep, score 93", "2 below your baseline of 60",
		"**Yesterday** (3 December): 12,922 steps", "Pool swimming at 18:30, 45 min, 1.50 km, avg HR 121"} {
		if !strings.Contains(md, s) {
			t.Errorf("en: no %q in\n%s", s, md)
		}
	}

	// A day the library has nothing of: said, never zeros.
	out, err = p.Day(ctx, DayOptions{Date: "2026-11-20"}, now)
	if err != nil {
		t.Fatal(err)
	}
	md = out["markdown"].(string)
	if !strings.Contains(md, "**Notte** (20 novembre): non rilevata.") || !strings.Contains(md, "**Ieri** (19 novembre): nessun dato.") ||
		!strings.Contains(md, "**Allenamenti di ieri**: nessuno.") || strings.Contains(md, "Prontezza") || strings.Contains(md, " 0 ") {
		t.Errorf("an empty day:\n%s", md)
	}

	for _, o := range []DayOptions{{Date: "2026-12-05"}, {Date: "2026-08-01"}, {Date: "4/12/2026"}, {Lang: "fr"}, {Level: 9}, {Heading: "a\nb"}} {
		if _, err := p.Day(ctx, o, now); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}
