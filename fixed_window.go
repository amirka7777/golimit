package golimit

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrInvalidConfig = errors.New("поля limit и windowSize должны быть строго положительны")
)

// FixedWindow 		 - структура реализующая логику простого ограничителя запросов
// limitRequest      - максимальное количество запросов
// windowSize        - продолжительность временного промежутка
// count             - количество разрешенных запросов
// windowStart       - время начала текущего интервала
type FixedWindow struct {
	mu           sync.Mutex
	limitRequest int64
	windowSize   time.Duration
	count        int64
	windowStart  time.Time
}

// Конструктор для инициализации FixedWindow
// Параметры, которые принимает конструктор - максимальное количество запросов и продолжительность временного промежутка
func NewFixedWindow(limit int64, windowSize time.Duration) (*FixedWindow, error) {

	if limit <= 0 || windowSize <= 0 {
		return nil, ErrInvalidConfig
	}

	return &FixedWindow{
		limitRequest: limit,
		windowSize:   windowSize,
		count:        0,
		windowStart:  time.Now(),
	}, nil

}

// Allow проверяет, можно ли разрешить очередной запрос

func (f *FixedWindow) Allow() bool {

	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(f.windowStart)

	if elapsed >= f.windowSize {
		f.count = 0
		f.windowStart = now
	}

	if f.count < f.limitRequest {
		f.count++
		return true
	}

	return false

}
