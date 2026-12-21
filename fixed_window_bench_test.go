package golimit_test

import (
	"testing"
	"time"

	"github.com/amirka7777/golimit"
)

func newBenchmarkLimiter(b *testing.B, limit int64) *golimit.FixedWindow {
	b.Helper()
	// Окно должно оставаться открытым на протяжении всего замера.
	limiter, err := golimit.NewFixedWindow(limit, time.Hour)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	return limiter
}

func BenchmarkFixedWindowAllowAllowed(b *testing.B) {
	limiter := newBenchmarkLimiter(b, int64(b.N))

	b.ResetTimer()
	for range b.N {
		limiter.Allow()
	}
}

func BenchmarkFixedWindowAllowRejected(b *testing.B) {
	limiter := newBenchmarkLimiter(b, 1)
	// Исчерпываем лимит до начала замера.
	if !limiter.Allow() {
		b.Fatal("Первый запрос должен быть разрешён")
	}

	b.ResetTimer()
	for range b.N {
		limiter.Allow()
	}
}

func BenchmarkFixedWindowAllowParallel(b *testing.B) {
	// Все горутины делят один лимит на суммарные b.N вызовов.
	limiter := newBenchmarkLimiter(b, int64(b.N))

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			limiter.Allow()
		}
	})
}
