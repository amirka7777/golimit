package golimit

import "sync"

// Ограничитель запросов который позволяет выделять каждому клиенту свой лимит
type KeyedLimiter struct {
	mu       sync.RWMutex
	limiters map[string]Limiter
	factory  func() Limiter
}

func NewKeyedLimiter(factory func() Limiter) (*KeyedLimiter, error) {

	if factory == nil {
		return nil, ErrInvalidConfig
	}

	keyedLimiter := &KeyedLimiter{
		limiters: make(map[string]Limiter),
		factory:  factory,
	}

	return keyedLimiter, nil

}
// метод allow проверяет очередной запрос для конкретного пользователя 
func (k *KeyedLimiter) Allow(key string) bool {

	k.mu.RLock()
	limiter, exists := k.limiters[key]
	k.mu.RUnlock()
	if exists {
		return limiter.Allow()
	}

	k.mu.Lock()
	limiter, exists = k.limiters[key]
	if !exists {
		limiter = k.factory()
		k.limiters[key] = limiter
	}
	k.mu.Unlock()

	return limiter.Allow()

}
