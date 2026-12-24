package golimit

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Каждый экземпляр разрешает только первый запрос.
type singleUseLimiter struct {
	used atomic.Bool
}

func (l *singleUseLimiter) Allow() bool {
	return !l.used.Swap(true)
}

type countingFactory struct {
	calls atomic.Int64
}

func (f *countingFactory) create() Limiter {
	f.calls.Add(1)
	return &singleUseLimiter{}
}

func newTestKeyedLimiter(t *testing.T, factory func() Limiter, opts ...KeyedOption) *KeyedLimiter {
	t.Helper()
	k, err := NewKeyedLimiter(factory, opts...)
	if k != nil {
		t.Cleanup(k.Close)
	}
	if err != nil || k == nil {
		t.Fatalf("Не удалось создать ограничитель, ошибка %v", err)
	}
	return k
}

func checkClientCount(t *testing.T, k *KeyedLimiter, want int) {
	t.Helper()
	if got := k.GetLen(); got != want {
		t.Fatalf("Число клиентов %d, ожидалось %d", got, want)
	}
}

func TestNewKeyedLimiter(t *testing.T) {
	var factory countingFactory
	k := newTestKeyedLimiter(t, factory.create)
	checkClientCount(t, k, 0)
	if k.stopCh != nil || k.doneCh != nil || k.cleanupInterval != 0 {
		t.Fatal("По умолчанию фоновая очистка должна быть отключена")
	}

	for _, tc := range []struct {
		name    string
		factory func() Limiter
		opts    []KeyedOption
	}{
		{"nil_factory", nil, nil},
		{"nil_option", factory.create, []KeyedOption{WithCleanup(time.Minute, time.Second), nil}},
		{"zero_ttl", factory.create, []KeyedOption{WithCleanup(0, time.Second)}},
		{"negative_ttl", factory.create, []KeyedOption{WithCleanup(-time.Second, time.Second)}},
		{"zero_interval", factory.create, []KeyedOption{WithCleanup(time.Minute, 0)}},
		{"negative_interval", factory.create, []KeyedOption{WithCleanup(time.Minute, -time.Second)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewKeyedLimiter(tc.factory, tc.opts...)
			if got != nil {
				t.Cleanup(got.Close)
				t.Error("При неверной конфигурации ожидался пустой указатель")
			}
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Ожидалась ошибка конфигурации, получено %v", err)
			}
		})
	}
}

func TestKeyedLimiterFactoryFailure(t *testing.T) {
	factoryPanic := errors.New("ошибка фабрики")
	for _, tc := range []struct {
		name string
		fail func() Limiter
	}{
		{"nil", func() Limiter { return nil }},
		{"typed_nil", func() Limiter { return (*FixedWindow)(nil) }},
		{"panic", func() Limiter { panic(factoryPanic) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			k := newTestKeyedLimiter(t, func() Limiter {
				calls++
				if calls == 1 {
					return tc.fail()
				}
				return &singleUseLimiter{}
			})

			func() {
				defer func() {
					if p := recover(); p == nil {
						t.Fatal("Ожидалась паника при создании клиента")
					} else if tc.name == "panic" && p != factoryPanic {
						t.Fatalf("Неожиданное значение паники фабрики: %v", p)
					}
				}()
				k.Allow("alice")
			}()

			// Других пользователей мьютекса нет, поэтому ждать освобождения не нужно.
			if !k.mu.TryLock() {
				t.Fatal("После паники глобальный мьютекс остался заблокирован")
			}
			n := len(k.limiters)
			k.mu.Unlock()
			if n != 0 {
				t.Fatalf("После ошибки фабрики в карте осталось записей: %d", n)
			}

			results := make(chan [4]bool, 1)
			go func() {
				results <- [4]bool{k.Allow("bob"), k.Allow("alice"), k.Allow("bob"), k.Allow("alice")}
			}()
			select {
			case got := <-results:
				if got != [4]bool{true, true, false, false} {
					t.Fatalf("Неверные результаты после восстановления для bob и alice: %v", got)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Вызовы Allow после паники фабрики не завершились за 2 секунды")
			}
			checkClientCount(t, k, 2)
			if calls != 3 {
				t.Fatalf("Фабрика вызвана %d раз, ожидалось 3", calls)
			}
		})
	}
}

func TestKeyedLimiterIndependentClients(t *testing.T) {
	var factory countingFactory
	k := newTestKeyedLimiter(t, factory.create)
	if factory.calls.Load() != 0 {
		t.Fatal("Фабрика вызвана до первого запроса")
	}
	for _, step := range []struct {
		key     string
		allowed bool
		clients int
	}{
		{"alice", true, 1}, {"alice", false, 1}, {"bob", true, 2}, {"alice", false, 2}, {"bob", false, 2},
	} {
		if got := k.Allow(step.key); got != step.allowed {
			t.Fatalf("Клиент %q получил %t, ожидалось %t", step.key, got, step.allowed)
		}
		checkClientCount(t, k, step.clients)
		if got := factory.calls.Load(); got != int64(step.clients) {
			t.Fatalf("Число вызовов фабрики %d, ожидалось %d", got, step.clients)
		}
	}
}

func TestKeyedLimiterConcurrentAllow(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"single_client", []string{"alice"}},
		{"multiple_clients", []string{"alice", "bob", "carol", "dave"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var factory countingFactory
			k := newTestKeyedLimiter(t, factory.create)
			allowed := make([]atomic.Int64, len(tc.keys))
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i, key := range tc.keys {
				for range 32 {
					wg.Go(func() {
						<-start
						if k.Allow(key) {
							allowed[i].Add(1)
						}
					})
				}
			}
			close(start)
			wg.Wait()
			for i, key := range tc.keys {
				if got := allowed[i].Load(); got != 1 {
					t.Errorf("Для клиента %q разрешено %d запросов, ожидался один", key, got)
				}
			}
			checkClientCount(t, k, len(tc.keys))
			if got := factory.calls.Load(); got != int64(len(tc.keys)) {
				t.Errorf("Фабрика вызвана %d раз для %d клиентов", got, len(tc.keys))
			}
		})
	}
}

func TestKeyedLimiterCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ttl = 10 * time.Second
		var factory countingFactory
		k := newTestKeyedLimiter(t, factory.create)
		if !k.Allow("idle") || !k.Allow("active") {
			t.Fatal("Первые запросы должны быть разрешены")
		}
		time.Sleep(ttl - time.Nanosecond)
		k.cleanup(ttl)
		checkClientCount(t, k, 2)
		if k.Allow("active") {
			t.Fatal("Повторный запрос должен быть отклонён")
		}
		// На границе TTL остаётся клиент, недавно получивший отказ.
		time.Sleep(time.Nanosecond)
		k.cleanup(ttl)
		checkClientCount(t, k, 1)
		if k.Allow("active") {
			t.Fatal("Активный клиент потерял свой лимит")
		}
		if !k.Allow("idle") || k.Allow("idle") {
			t.Fatal("Для удалённого клиента ожидался новый одноразовый лимит")
		}
		checkClientCount(t, k, 2)
		if got := factory.calls.Load(); got != 3 {
			t.Fatalf("Фабрика вызвана %d раз, ожидалось три", got)
		}
	})
}

type alwaysAllowLimiter struct{}

func (alwaysAllowLimiter) Allow() bool { return true }

func TestKeyedLimiterLastSeen(t *testing.T) {
	for _, tc := range []struct {
		name    string
		factory func() Limiter
		allowed bool
	}{
		{"allowed", func() Limiter { return alwaysAllowLimiter{} }, true},
		{"denied", func() Limiter { return &singleUseLimiter{} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				k := newTestKeyedLimiter(t, tc.factory)
				k.Allow("alice")
				time.Sleep(time.Second)
				if got := k.Allow("alice"); got != tc.allowed {
					t.Fatalf("Повторный запрос вернул %t, ожидалось %t", got, tc.allowed)
				}
				if got := k.limiters["alice"].lastSeen; !got.Equal(time.Now()) {
					t.Fatalf("Время последнего запроса %v, ожидалось %v", got, time.Now())
				}
			})
		})
	}
}

func TestKeyedLimiterPeriodicCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 10 * time.Millisecond
		const ttl = 15 * time.Millisecond
		var factory countingFactory
		k := newTestKeyedLimiter(t, factory.create, WithCleanup(ttl, interval))
		defer k.Close()
		if k.stopCh == nil || k.doneCh == nil || k.ttl != ttl || k.cleanupInterval != interval {
			t.Fatal("Неверная конфигурация фоновой очистки")
		}
		synctest.Wait()
		for range 2 {
			if !k.Allow("alice") {
				t.Fatal("Ожидался новый лимит клиента")
			}
			// Виртуальное время ограничивает ожидание двумя периодами.
			time.Sleep(ttl)
			synctest.Wait()
			checkClientCount(t, k, 1)
			time.Sleep(2*interval - ttl)
			synctest.Wait()
			checkClientCount(t, k, 0)
		}
	})
}

func TestKeyedLimiterConcurrentCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var factory countingFactory
		k := newTestKeyedLimiter(t, factory.create)
		keys := []string{"alice", "bob", "carol"}
		for _, key := range keys {
			k.Allow(key)
		}
		time.Sleep(time.Second)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, key := range keys {
			wg.Go(func() {
				<-start
				for range 100 {
					k.Allow(key)
				}
			})
		}
		wg.Go(func() {
			<-start
			for range 100 {
				k.cleanup(time.Second)
			}
		})
		wg.Go(func() {
			<-start
			for range 100 {
				if n := k.GetLen(); n < 0 || n > len(keys) {
					t.Errorf("Недопустимое число клиентов %d", n)
					return
				}
			}
		})
		close(start)
		wg.Wait()
		checkClientCount(t, k, len(keys))
		for _, key := range keys {
			if k.Allow(key) {
				t.Errorf("Потерян лимит клиента %q", key)
			}
		}
	})
}

func TestKeyedLimiterCloseWithoutCleanup(t *testing.T) {
	var factory countingFactory
	k := newTestKeyedLimiter(t, factory.create)
	k.Close()
	k.Close()
	if !k.Allow("alice") {
		t.Fatal("После закрытия первый запрос должен быть разрешён")
	}
}

func TestKeyedLimiterConcurrentClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var factory countingFactory
		k := newTestKeyedLimiter(t, factory.create, WithCleanup(time.Second, time.Second))
		defer k.Close()
		k.Allow("alice")
		synctest.Wait()
		select {
		case <-k.doneCh:
			t.Fatal("Фоновая очистка завершилась до закрытия")
		default:
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 16 {
			wg.Go(func() {
				<-start
				k.Close()
				select {
				case <-k.doneCh:
				default:
					t.Error("Метод Close вернулся до завершения фоновой очистки")
				}
			})
		}
		close(start)
		wg.Wait()
		k.Close()
		time.Sleep(3 * time.Second)
		checkClientCount(t, k, 1)
		if k.Allow("alice") || !k.Allow("bob") {
			t.Fatal("После закрытия должны сохраняться старые лимиты и создаваться новые")
		}
	})
}
