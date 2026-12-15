// See LICENSE file in the project root for license information.

package netretry

import (
	"math/rand/v2"
	"time"
)

type Backoff struct {
	current time.Duration
	initial time.Duration
	max     time.Duration
}

func NewBackoff(initial, max time.Duration) *Backoff {
	if initial <= 0 {
		initial = 1 * time.Second
	}
	if max <= 0 {
		max = 30 * time.Second
	}
	if max < initial {
		max = initial
	}
	return &Backoff{current: initial, initial: initial, max: max}
}

func Jitter(delay time.Duration) time.Duration {
	spread := delay / 5
	if spread <= 0 {
		return delay
	}
	return delay - spread + time.Duration(rand.Uint64N(uint64(spread)+1))
}

func (b *Backoff) Next() time.Duration {
	if b.current < b.initial {
		b.current = b.initial
	}
	val := b.current
	if b.current >= b.max-b.current {
		b.current = b.max
	} else {
		b.current *= 2
	}
	return val
}

func (b *Backoff) Reset() {
	b.current = b.initial
}
