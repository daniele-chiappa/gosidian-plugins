package main

import (
	"context"
	"testing"
)

// What a workout did not measure comes as null, never as the 0 of the
// distance indoors or the -200 m of the altitude that Zepp gives for it;
// a sample's distance at the start is a true 0 and stays.
func TestWorkoutMissingValues(t *testing.T) {
	p, _ := periodsPlugin(t)
	ctx := context.Background()

	out, err := p.read(ctx, "get_workout_detail", map[string]any{"workoutId": "indoor"})
	if err != nil {
		t.Fatal(err)
	}
	w := out["workout"].(map[string]any)
	for _, k := range []string{"distance_meters", "min_altitude_m", "max_altitude_m"} {
		if v, ok := w[k]; !ok || v != nil {
			t.Errorf("%s: %v (present %v), want null", k, v, ok)
		}
	}
	if w["avg_hr"] != float64(93) {
		t.Errorf("avg_hr %v", w["avg_hr"])
	}

	out, err = p.read(ctx, "list_workouts", nil)
	if err != nil {
		t.Fatal(err)
	}
	ws := out["workouts"].([]any)
	if d := ws[0].(map[string]any)["distanceMeters"]; d != nil {
		t.Errorf("strength's distance %v, want null", d)
	}
	if d := ws[1].(map[string]any)["distanceMeters"]; d != 5012.5 {
		t.Errorf("run's distance %v", d)
	}

	out, err = p.read(ctx, "get_workout_series", map[string]any{"workoutId": "1", "section": "samples"})
	if err != nil {
		t.Fatal(err)
	}
	items := out["items"].([]any)
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["altitude_m"] != nil || first["distance_m"] != float64(0) || second["altitude_m"] != 12.5 {
		t.Errorf("samples %v", items)
	}
}
