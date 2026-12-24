package golimit

import (
	"sync"
	"time"
)

// KeyedLimiter управляет независимыми лимитерами
// для каждого клиентского ключа.
//
// Создавайте KeyedLimiter через [NewKeyedLimiter]. Вызов Allow на нулевом
// значении KeyedLimiter приводит к панике. Лимитер для каждого ключа
// создаётся при первом обращении клиента.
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
// Фабрика factory вызывается при первом обращении к ключу, а после
// удаления записи — при следующем обращении к этому ключу. Вызовы фабрики
// в рамках одного лимитера выполняются последовательно.
//
// Опции opts применяются по порядку. Если factory или очередная опция
// равна nil, функция возвращает nil и [ErrInvalidConfig]. При ошибке
// опции функция возвращает nil и эту ошибку.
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

// Allow возвращает true, если лимитер для ключа key разрешил запрос.
// При отказе возвращает false. Оба результата обновляют время
// последнего обращения клиента.
//
// Для одного ключа проверки выполняются последовательно, для разных
// ключей могут выполняться параллельно. Если фабрика возвращает nil,
// в том числе типизированный nil, Allow вызывает панику.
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

// Close останавливает автоматическую очистку и ждёт завершения
// фоновой горутины. Если очистка не включена, Close ничего не делает.
//
// Close можно вызывать повторно и из нескольких горутин одновременно.
// Существующие записи сохраняются. После Close метод [KeyedLimiter.Allow]
// продолжает обслуживать существующие и новые ключи.
func (k *KeyedLimiter) Close() {

	if k.stopCh == nil {
		return
	}

	k.stopOnce.Do(func() {
		close(k.stopCh)
	})

	<-k.doneCh

}

// GetLen возвращает число хранимых ключей, включая ещё не удалённые
// записи с истёкшим TTL. При конкурентной работе число ключей может
// измениться сразу после вызова.
func (k *KeyedLimiter) GetLen() int {

	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.limiters)

}
