package golimit_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/amirka7777/golimit"
)

func newLimiter(t *testing.T, limit int64, windowSize time.Duration) *golimit.FixedWindow {
	t.Helper()
	limiter, err := golimit.NewFixedWindow(limit, windowSize)
	if err != nil || limiter == nil {
		t.Fatalf("Не удалось создать ограничитель с лимитом %d и окном %v, ошибка: %v", limit, windowSize, err)
	}
	return limiter
}

func TestNewFixedWindow(t *testing.T) {
	t.Run("minimum_positive_values", func(t *testing.T) {
		newLimiter(t, 1, time.Nanosecond)
	})

	for _, tc := range []struct {
		name       string
		limit      int64
		windowSize time.Duration
	}{
		{"zero_limit", 0, time.Second},
		{"negative_limit", -1, time.Second},
		{"zero_window", 1, 0},
		{"negative_window", 1, -time.Nanosecond},
		{"both_zero", 0, 0},
		{"both_negative", -1, -time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limiter, err := golimit.NewFixedWindow(tc.limit, tc.windowSize)
			if !errors.Is(err, golimit.ErrInvalidConfig) {
				t.Errorf("Ожидалась ошибка ErrInvalidConfig, получено %v", err)
			}
			if limiter != nil {
				t.Error("При неверных параметрах ожидался nil вместо ограничителя")
			}
		})
	}
}

func TestFixedWindowAllow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int64
		want  []bool
	}{
		{"single_request", 1, []bool{true, false, false}},
		{"multiple_requests", 3, []bool{true, true, true, false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limiter := newLimiter(t, tc.limit, time.Hour)
			for i, want := range tc.want {
				if got := limiter.Allow(); got != want {
					t.Errorf("Запрос №%d: Allow() вернул %t, ожидалось %t", i+1, got, want)
				}
			}
		})
	}
}

func TestFixedWindowReset(t *testing.T) {
	const window = time.Second
	for _, tc := range []struct {
		name    string
		elapsed time.Duration
	}{
		{"at_boundary", window},
		{"after_expiration", window + time.Millisecond},
		{"after_several_windows", 3 * window},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				limiter := newLimiter(t, 2, window)
				// Виртуальное время позволяет проверить границу с точностью до наносекунды.
				time.Sleep(window / 2)
				if !limiter.Allow() || !limiter.Allow() {
					t.Fatal("Оба запроса в первом окне должны быть разрешены")
				}
				time.Sleep(window/2 - time.Nanosecond)
				if limiter.Allow() {
					t.Fatal("За наносекунду до конца окна исчерпанный лимит ещё должен действовать")
				}
				time.Sleep(tc.elapsed - (window - time.Nanosecond))
				for i, want := range []bool{true, true, false} {
					if got := limiter.Allow(); got != want {
						t.Errorf("Запрос №%d в новом окне: Allow() вернул %t, ожидалось %t", i+1, got, want)
					}
				}
			})
		})
	}
}

func TestFixedWindowConcurrentAllow(t *testing.T) {
	const requests = 1000
	const limit = 100
	limiter := newLimiter(t, limit, time.Hour)
	start := make(chan struct{})
	results := make(chan bool, requests)
	for range requests {
		go func() {
			<-start
			results <- limiter.Allow()
		}()
	}
	close(start)

	allowed := 0
	for range requests {
		if <-results {
			allowed++
		}
	}
	if allowed != limit {
		t.Errorf("Разрешено %d запросов из %d, ожидалось ровно %d", allowed, requests, limit)
	}
}
