package conformance

import (
	"slices"
	"testing"
)

func TestA2ACoreSkills(t *testing.T) {
	got, err := A2ACoreSkills()
	if err != nil {
		t.Fatalf("A2ACoreSkills: %v", err)
	}
	want := []string{"log-workout", "exercise-lookup", "get-workouts", "personal-records", "exercise-progress"}
	if !slices.Equal(got, want) {
		t.Errorf("core skills = %v, want %v", got, want)
	}
}
