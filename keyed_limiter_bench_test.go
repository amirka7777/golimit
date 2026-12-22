package golimit

import (
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func newKeyedBenchmarkLimiter(b *testing.B, limit int64, opts ...KeyedOption) *KeyedLimiter {
	b.Helper()
	k, err := NewKeyedLimiter(func() Limiter {
		l, err := NewFixedWindow(limit, time.Hour)
		if err != nil {
			panic(err)
		}
		return l
	}, opts...)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(k.Close)
	b.ReportAllocs()
	return k
}

func keyedBenchmarkKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = "client-" + strconv.Itoa(i)
	}
	return keys
}

func BenchmarkKeyedLimiterAllowAllowed(b *testing.B) {
	k := newKeyedBenchmarkLimiter(b, int64(b.N)+1)
	k.Allow("client")
	b.ResetTimer()
	for range b.N {
		k.Allow("client")
	}
}

func BenchmarkKeyedLimiterAllowRejected(b *testing.B) {
	k := newKeyedBenchmarkLimiter(b, 1)
	// Исчерпываем лимит до начала замера.
	k.Allow("client")
	b.ResetTimer()
	for range b.N {
		k.Allow("client")
	}
}

func benchmarkKeyedParallel(b *testing.B, n int, opts ...KeyedOption) {
	k := newKeyedBenchmarkLimiter(b, int64(b.N)+1, opts...)
	keys := keyedBenchmarkKeys(n)
	for _, key := range keys {
		k.Allow(key)
	}
	var worker atomic.Uint64
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		// Каждая горутина обходит ключи по кругу со своей начальной позиции.
		i := int((worker.Add(1) - 1) % uint64(n))
		for pb.Next() {
			k.Allow(keys[i])
			i++
			if i == n {
				i = 0
			}
		}
	})
}

func BenchmarkKeyedLimiterAllowParallel(b *testing.B) {
	for _, n := range []int{1, 10, 100, 1000} {
		b.Run("clients="+strconv.Itoa(n), func(b *testing.B) { benchmarkKeyedParallel(b, n) })
	}
}

func BenchmarkKeyedLimiterAllowParallelTTL(b *testing.B) {
	// Сравниваем с 1000 активных клиентов без фонового обхода.
	benchmarkKeyedParallel(b, 1000, WithCleanUp(time.Minute, time.Millisecond))
}

func BenchmarkKeyedLimiterNewClient(b *testing.B) {
	k := newKeyedBenchmarkLimiter(b, 1)
	keys := keyedBenchmarkKeys(4096)
	b.ResetTimer()
	for i := 0; i < b.N; {
		// Каждая партия начинает с пустой карты и включает стоимость её роста.
		end := min(len(keys), b.N-i)
		for _, key := range keys[:end] {
			k.Allow(key)
		}
		i += end
		if i < b.N {
			b.StopTimer()
			k.limiters = make(map[string]*clientEntry)
			b.StartTimer()
		}
	}
}

func BenchmarkKeyedLimiterGetLen(b *testing.B) {
	k := newKeyedBenchmarkLimiter(b, 1)
	for _, key := range keyedBenchmarkKeys(1000) {
		k.Allow(key)
	}
	b.ResetTimer()
	for range b.N {
		k.GetLen()
	}
}

func BenchmarkKeyedLimiterCleanup(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		b.Run("entries="+strconv.Itoa(n), func(b *testing.B) {
			// Готовим несколько карт за раз, чтобы реже переключать таймер.
			keys := keyedBenchmarkKeys(n)
			batch := make([]*KeyedLimiter, 10000/n)
			for i := range batch {
				batch[i] = newKeyedBenchmarkLimiter(b, 1)
			}
			entries := make([]clientEntry, 10000)
			expired := time.Now().Add(-2 * time.Minute)
			for i := range entries {
				entries[i].lastSeen = expired
			}
			b.ResetTimer()
			for i := 0; i < b.N; {
				b.StopTimer()
				current := batch[:min(len(batch), b.N-i)]
				for j, k := range current {
					for p, key := range keys {
						k.limiters[key] = &entries[j*n+p]
					}
				}
				b.StartTimer()
				// Одна операция удаляет все n записей одной карты.
				for _, k := range current {
					k.cleanup(time.Minute)
				}
				i += len(current)
			}
		})
	}
}
