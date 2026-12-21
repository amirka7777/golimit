package golimit

import (
	"sync"
	"time"
)

// Ограничитель запросов который позволяет выделять каждому клиенту свой лимит
type KeyedLimiter struct {
	mu       sync.RWMutex
	limiters map[string]*clientEntry
	factory  func() Limiter
}

type clientEntry struct {
	limiter  Limiter
	lastSeen time.Time
}

func NewKeyedLimiter(factory func() Limiter) (*KeyedLimiter, error) {

	if factory == nil {
		return nil, ErrInvalidConfig
	}

	keyedLimiter := &KeyedLimiter{
		limiters: make(map[string]*clientEntry),
		factory:  factory,
	}

	return keyedLimiter, nil

}

// метод allow проверяет очередной запрос для конкретного пользователя
func (k *KeyedLimiter) Allow(key string) bool {

	k.mu.Lock()
	defer k.mu.Unlock()

	entry, exists := k.limiters[key]
	if !exists {
		entry = &clientEntry{
			limiter: k.factory(),
		}
		k.limiters[key] = entry
	}

	entry.lastSeen = time.Now()
	return entry.limiter.Allow()

}
