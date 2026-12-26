package main

import (
	"context"
	"time"
)

// A value Zepp gives as 0 when nothing was measured. A day's summary is
// there also when the watch stayed off the wrist, from the phone's sync,
// with 0 steps: ZeppBridge keeps it as it comes. What the plugin gives
// says it as the tools promise, null, and a true zero stays.

// defaultMinWorn is how many hours the watch must be worn for a day's
// steps and stress to count, and for its 0 to be a measure.
const defaultMinWorn = 12

// neverZero are the values of a day whose scale has no 0: a heart rate, an
// HRV, their baselines, the stress (1 to 100), a sleep's score (1 to 100).
var neverZero = []string{"restingHr", "rhrBaseline", "sleepHrv", "hrvBaseline", "stress", "sleepScore"}

// ofTheNight are the values of a day that only a night's sleep gives.
var ofTheNight = []string{"sleepMinutes", "sleepScore", "deepMinutes", "remMinutes", "readiness"}

// ofTheWrist are the values of a day whose 0 is a measure when the watch
// was worn, and says nothing when it was not.
var ofTheWrist = []string{"steps", "trainingLoad"}

func isZero(v any) bool {
	f, ok := v.(float64)
	return ok && f == 0
}

// contextRows are the days of a training context, each with its date.
func contextRows(out map[string]any) []map[string]any {
	list, _ := out["days"].([]any)
	rows := make([]map[string]any, 0, len(list))
	for _, x := range list {
		if r, ok := x.(map[string]any); ok {
			rows = append(rows, r)
		}
	}
	return rows
}

// nullImpossibleZeros makes null the zeros of a training context's days
// that no watch measures. With no minute slept, the zeros of the night's
// other values are none's either.
func nullImpossibleZeros(out map[string]any) {
	for _, r := range contextRows(out) {
		for _, k := range neverZero {
			if isZero(r[k]) {
				r[k] = nil
			}
		}
		if r["sleepMinutes"] == nil || isZero(r["sleepMinutes"]) {
			for _, k := range ofTheNight {
				if isZero(r[k]) {
					r[k] = nil
				}
			}
		}
	}
}

// nullUnworn makes null a day's zeros when the watch was worn, those
// minutes, less than minWorn hours.
func nullUnworn(row map[string]any, worn, minWorn float64) {
	if worn >= minWorn*60 {
		return
	}
	for _, k := range ofTheWrist {
		if isZero(row[k]) {
			row[k] = nil
		}
	}
}

// contextWorn tells a training context's true zeros from the missing ones
// by the minutes the watch was worn, counted only for the days that have
// a 0.
func (p *Plugin) contextWorn(ctx context.Context, out map[string]any, minWorn float64, now time.Time) error {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, r := range contextRows(out) {
		zero := false
		for _, k := range ofTheWrist {
			zero = zero || isZero(r[k])
		}
		if !zero {
			continue
		}
		worn := 0.0
		date, _ := r["date"].(string)
		if d, err := time.ParseInLocation(time.DateOnly, date, now.Location()); err == nil {
			w, err := p.wornByDay(ctx, d, d, today)
			if err != nil {
				return err
			}
			worn = w[date]
		}
		nullUnworn(r, worn, minWorn)
	}
	return nil
}
