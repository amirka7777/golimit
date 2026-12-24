package golimit

import (
	"errors"
	"sync"
	"time"
)

var (
	// ErrInvalidConfig сообщает о недопустимых параметрах лимитера:
	// неположительном лимите, размере окна, TTL или интервале очистки,
	// а также о nil вместо фабрики или опции.
	ErrInvalidConfig = errors.New("неправильная конфигурации limiter")
)

// FixedWindow ограничивает число разрешённых запросов в каждом окне
// фиксированной длительности. Первое окно начинается при создании лимитера.
//
// FixedWindow безопасен для конкурентного использования.
// После начала работы его нельзя копировать.
type FixedWindow struct {
	mu           sync.Mutex
	limitRequest int64
	windowSize   time.Duration
	count        int64
	windowStart  time.Time
}

// NewFixedWindow возвращает лимитер, разрешающий до limit запросов
// за окно длительностью windowSize. Если limit или windowSize
// неположительны, функция возвращает nil и [ErrInvalidConfig].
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

// Allow возвращает true и учитывает запрос, если лимит ещё не исчерпан.
// Иначе Allow возвращает false. Первый вызов после истечения окна
// открывает новое окно с момента вызова и сбрасывает счётчик.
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
