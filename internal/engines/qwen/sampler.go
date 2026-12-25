package qwen

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

// sampling is how one of many numbers is chosen by its score.
type sampling struct {
	temperature float64
	topK        int     // only the likeliest, so many
	topP        float64 // only the likeliest that add up to this share
}

// sampler chooses one number after another. The same seed makes the same choices.
type sampler struct {
	random *rand.Rand
	list   []candidate
}

type candidate struct {
	id    int
	score float64
	share float64
}

func newSampler(seed int64) *sampler {
	return &sampler{random: rand.New(rand.NewPCG(uint64(seed), 0))}
}

// never is the score of what may not come next.
var never = float32(math.Inf(-1))

func (s *sampler) next(scores []float32, how sampling) int {
	list := s.candidates(scores, how)
	left := s.random.Float64()
	for _, c := range list {
		if left -= c.share; left < 0 {
			return c.id
		}
	}
	return list[len(list)-1].id // rounding left a little
}

// candidates returns what may come next, the likeliest first.
func (s *sampler) candidates(scores []float32, how sampling) []candidate {
	s.list = s.list[:0]
	for id, v := range scores {
		if v != never {
			s.list = append(s.list, candidate{id: id, score: float64(v) / how.temperature})
		}
	}
	slices.SortFunc(s.list, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.id, b.id))
	})
	list := s.list[:min(max(1, how.topK), len(s.list))]
	share(list)
	total := 0.0
	for i, c := range list {
		if i > 0 && total >= how.topP {
			list = list[:i]
			share(list)
			break
		}
		total += c.share
	}
	return list
}

// share turns scores into shares that add up to 1.
func share(list []candidate) {
	sum := 0.0
	for i := range list {
		list[i].share = math.Exp(list[i].score - list[0].score)
		sum += list[i].share
	}
	for i := range list {
		list[i].share /= sum
	}
}

// discourage makes numbers that were used before less likely.
func discourage(scores []float32, used map[int]bool, penalty float32) {
	for id := range used {
		if scores[id] < 0 {
			scores[id] *= penalty
		} else {
			scores[id] /= penalty
		}
	}
}
