package golimit

import (
	"sync"
	"time"
)

// KeyedLimiter управляет независимыми лимитерами
// для каждого клиентского ключа.
//
// Лимитеры создаются при первом обращении клиента.
//
// Без автоматической очистки количество хранимых
// клиентов может неограниченно увеличиваться.
//
// Для удаления неактивных клиентов используйте
// опцию WithCleanup.
//
// KeyedLimiter безопасен для конкурентного использования.
// Не должен копироваться после начала использования.
type KeyedLimiter struct {
	mu              sync.RWMutex
	limiters        map[string]*clientEntry
	factory         func() Limiter
	ttl             time.Duration
	cleanupInterval time.Duration
	stopCh          chan struct{}
	doneCh          chan struct{}
	stopOnce        sync.Once
}

// Структура конкретного клиента
type clientEntry struct {
	mu       sync.Mutex
	limiter  Limiter
	lastSeen time.Time
}

// NewKeyedLimiter создаёт лимитер с независимым
// ограничением запросов для каждого ключа.
//
// Фабрика должна возвращать новый независимый лимитер
// при каждом вызове.
//
// Фабрика не должна возвращать nil, включая
// типизированный nil. Нарушение этого условия
// приводит к панике при создании клиента.
//
// Фабрика не должна вызывать методы создаваемого
// KeyedLimiter.
//
// При включённой автоматической очистке необходимо
// вызвать Close для остановки фоновой горутины.
func NewKeyedLimiter(factory func() Limiter, opts ...KeyedOption) (*KeyedLimiter, error) {

	if factory == nil {
		return nil, ErrInvalidConfig
	}

	keyedLimiter := &KeyedLimiter{
		limiters: make(map[string]*clientEntry),
		factory:  factory,
	}

	for _, opt := range opts {
		if opt == nil {
			return nil, ErrInvalidConfig
		}
		err := opt(keyedLimiter)
		if err != nil {
			return nil, err
		}
	}

	if keyedLimiter.cleanupInterval > 0 {
		keyedLimiter.stopCh = make(chan struct{})
		keyedLimiter.doneCh = make(chan struct{})

		go keyedLimiter.runCleanup()
	}

	return keyedLimiter, nil

}

func (k *KeyedLimiter) getOrCreateEntry(key string) *clientEntry {

	k.mu.Lock()
	defer k.mu.Unlock()

	entry, exists := k.limiters[key]
	if !exists {
		entry = &clientEntry{
			limiter: k.factory(),
		}

		if isNilLimiter(entry.limiter) {
			panic("фабрика вернула nil вместо лимитера")
		}
		k.limiters[key] = entry
	}

	entry.mu.Lock()
	return entry

}

// метод allow проверяет очередной запрос для конкретного пользователя
func (k *KeyedLimiter) Allow(key string) bool {
	k.mu.RLock()
	entry, exists := k.limiters[key]

	if !exists {
		k.mu.RUnlock()
		entry = k.getOrCreateEntry(key)
	} else {
		entry.mu.Lock()
		k.mu.RUnlock()
	}

	defer entry.mu.Unlock()

	allowed := entry.limiter.Allow()
	entry.lastSeen = time.Now()

	return allowed
}

// Метод cleanup - вызывается для очистки неактивных клиентов, используя TTL
func (k *KeyedLimiter) cleanup(ttl time.Duration) {

	k.mu.Lock()
	defer k.mu.Unlock()

	for key, entry := range k.limiters {

		entry.mu.Lock()

		now := time.Now()
		if now.Sub(entry.lastSeen) >= ttl {
			delete(k.limiters, key)
		}

		entry.mu.Unlock()

	}

}

// Метод который будет автоматически вызывать очистку
func (k *KeyedLimiter) runCleanup() {

	tiker := time.NewTicker(k.cleanupInterval)
	defer close(k.doneCh)

	defer tiker.Stop()

	for {
		select {
		case <-tiker.C:
			k.cleanup(k.ttl)
		case <-k.stopCh:
			return
		}
	}

}

func (k *KeyedLimiter) Close() {

	if k.stopCh == nil {
		return
	}

	k.stopOnce.Do(func() {
		close(k.stopCh)
	})

	<-k.doneCh

}

func (k *KeyedLimiter) GetLen() int {

	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.limiters)

}
