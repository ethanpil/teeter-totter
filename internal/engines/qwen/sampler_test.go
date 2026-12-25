package qwen

import (
	"math"
	"slices"
	"testing"
)

func TestCandidates(t *testing.T) {
	scores := []float32{1, never, 3, 2, 3}
	e := math.E
	for _, c := range []struct {
		name string
		how  sampling
		ids  []int
		want []float64
	}{
		{"all", sampling{1, 50, 1}, []int{2, 4, 3, 0}, []float64{e * e, e * e, e, 1}},
		{"cooler", sampling{0.5, 50, 1}, []int{2, 4, 3, 0}, []float64{e * e * e * e, e * e * e * e, e * e, 1}},
		{"three likeliest", sampling{1, 3, 1}, []int{2, 4, 3}, []float64{e, e, 1}},
		{"at least one", sampling{1, 0, 1}, []int{2}, []float64{1}},
		{"likeliest 70 %", sampling{1, 50, 0.7}, []int{2, 4}, []float64{1, 1}},
		{"likeliest 10 %", sampling{1, 50, 0.1}, []int{2}, []float64{1}},
	} {
		total := 0.0
		for _, x := range c.want {
			total += x
		}
		got := newSampler(1).candidates(scores, c.how)
		if len(got) != len(c.ids) {
			t.Errorf("%s: got %+v", c.name, got)
			continue
		}
		for i, x := range got {
			if x.id != c.ids[i] || math.Abs(x.share-c.want[i]/total) > 1e-9 {
				t.Errorf("%s: number %d is %+v, want %d with %v", c.name, i, x, c.ids[i], c.want[i]/total)
			}
		}
	}
}

func TestSeeds(t *testing.T) {
	scores := make([]float32, 100)
	draw := func(seed int64) (out []int) {
		s := newSampler(seed)
		for range 20 {
			out = append(out, s.next(scores, sampling{0.9, 50, 1}))
		}
		return out
	}
	if !slices.Equal(draw(5), draw(5)) || slices.Equal(draw(5), draw(6)) {
		t.Error("the same seed must give the same numbers, and another one others")
	}
}

func TestScores(t *testing.T) {
	scores := []float32{2, -2, 2, -2}
	discourage(scores, map[int]bool{0: true, 1: true}, 2)
	if !slices.Equal(scores, []float32{1, -4, 2, -2}) {
		t.Error("discouraged:", scores)
	}
	for _, end := range []bool{false, true} {
		scores := make([]float32, speechCodes)
		onlySounds(scores, end)
		for id, x := range scores {
			if allowed := id < soundCodes || id == speechEnd && end; (x == 0) != allowed {
				t.Fatalf("end %v: %d has %v", end, id, x)
			}
		}
	}
}
