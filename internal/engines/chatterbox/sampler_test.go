package chatterbox

import (
	"math"
	"slices"
	"testing"
)

func TestShares(t *testing.T) {
	g := readJSON[struct {
		Scores []float32
		Cases  []struct {
			Prev        []int
			Temperature float64
			TopK        int     `json:"top_k"`
			TopP        float64 `json:"top_p"`
			Penalty     float64
			Probs       []float64
		}
	}](t, "testdata/sampler.json")
	for _, c := range g.Cases {
		s := newSampler(sampling{temperature: c.Temperature, topK: c.TopK, topP: c.TopP, penalty: c.Penalty}, 1)
		for _, id := range c.Prev {
			s.used[id] = true
		}
		got := make([]float64, len(g.Scores))
		for _, x := range s.candidates(g.Scores) {
			got[x.id] = x.share
		}
		for i := range got {
			if math.Abs(got[i]-c.Probs[i]) > 2e-5 {
				t.Errorf("%+v: number %d has %v, want %v", c, i, got[i], c.Probs[i])
			}
		}
	}
}

func TestRepeated(t *testing.T) {
	row := func(n int, ids ...int64) (out []int64) {
		for i := range n {
			out = append(out, ids[i%len(ids)])
		}
		return out
	}
	for _, c := range []struct {
		name         string
		speech, want []int64
	}{
		{"nothing yet", nil, nil},
		{"too short to tell", row(stuckAfter-1, 7), nil},
		{"one number", row(stuckAfter, 7), []int64{7}},
		{"three in turn", row(stuckAfter, 9, 7, 8), []int64{7, 8, 9}},
		{"four in turn", row(stuckAfter, 9, 7, 8, 6), nil},
		{"after speech", append(row(100, 1, 2, 3, 4, 5), row(stuckAfter, 7)...), []int64{7}},
		{"going on again", append(row(stuckAfter, 7), 1, 2, 3), nil},
	} {
		before := slices.Clone(c.speech)
		if got := repeated(c.speech); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if !slices.Equal(before, c.speech) {
			t.Errorf("%s: the speech was changed", c.name)
		}
	}
}

func TestChoices(t *testing.T) {
	scores := make([]float32, scoresPerStep)
	for i := range scores {
		scores[i] = float32(i%7) / 3
	}
	draw := func(s sampling, seed int64) []int {
		var out []int
		sampler := newSampler(s, seed)
		for range 50 {
			out = append(out, sampler.next(scores))
		}
		return out
	}
	usual := sampling{temperature: 0.8, topP: 0.95, topK: 1000, penalty: 1.2}
	first := draw(usual, 5)
	if !slices.Equal(first, draw(usual, 5)) {
		t.Error("the same seed gives other choices")
	}
	if slices.Equal(first, draw(usual, 6)) {
		t.Error("another seed gives the same choices")
	}
	for _, s := range []sampling{{temperature: 0.8, topP: 1, topK: 0, penalty: 1}, {temperature: 0.8, topP: 0, topK: 9999, penalty: 1}} {
		if got := draw(s, 5); got[0] != 6 || got[49] != 6 {
			t.Errorf("%+v: got %v, want only the likeliest", s, got)
		}
	}
}
