package chatterbox

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

// sampling is how the next number of the speech is chosen.
type sampling struct {
	temperature float64
	topP        float64 // only the likeliest that add up to this share
	topK        int     // only so many
	penalty     float64 // for those that were used before
}

// sampler chooses one number after another. The same seed makes the same choices.
type sampler struct {
	sampling
	random *rand.Rand
	used   map[int]bool
	list   []candidate
}

type candidate struct {
	id    int
	score float64
	share float64
}

func newSampler(s sampling, seed int64) *sampler {
	return &sampler{sampling: s, random: rand.New(rand.NewPCG(uint64(seed), 0)), used: map[int]bool{startOfSpeech: true}}
}

// next chooses from the scores of the language model.
func (s *sampler) next(scores []float32) int {
	left := s.random.Float64()
	list := s.candidates(scores)
	id := list[len(list)-1].id // when rounding leaves a little
	for _, c := range list {
		if left -= c.share; left < 0 {
			id = c.id
			break
		}
	}
	if len(s.used) == 1 {
		delete(s.used, startOfSpeech) // it only counts for the first choice
	}
	s.used[id] = true
	return id
}

// candidates returns what may come next, the likeliest first before the penalty.
// The order of the steps is that of the makers.
func (s *sampler) candidates(scores []float32) []candidate {
	s.list = s.list[:0]
	for id, v := range scores {
		s.list = append(s.list, candidate{id: id, score: float64(v) / s.temperature})
	}
	slices.SortFunc(s.list, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.id, b.id))
	})
	list := s.list[:min(max(1, s.topK), len(s.list))]
	share(list)
	total := 0.0
	for i := range list {
		if i > 0 && total >= s.topP {
			list = list[:i]
			break
		}
		total += list[i].share
	}
	for i := range list {
		c := &list[i]
		switch {
		case !s.used[c.id]:
		case c.score < 0:
			c.score *= s.penalty
		default:
			c.score /= s.penalty
		}
	}
	share(list)
	return list
}

// share turns scores into shares that add up to 1.
func share(list []candidate) {
	most, sum := math.Inf(-1), 0.0
	for _, c := range list {
		most = max(most, c.score)
	}
	for i := range list {
		list[i].share = math.Exp(list[i].score - most)
		sum += list[i].share
	}
	for i := range list {
		list[i].share /= sum
	}
}
