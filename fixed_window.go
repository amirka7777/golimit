package golimit

import (
	"errors"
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
