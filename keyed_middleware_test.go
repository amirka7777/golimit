package golimit

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestIPKey(t *testing.T) {
	for _, tc := range []struct{ name, addr, want string }{
		{"IPv4WithPort", "192.0.2.1:1234", "192.0.2.1"},
		{"SameIPDifferentPort", "192.0.2.1:5678", "192.0.2.1"},
		{"IPv6WithPort", "[2001:db8::1]:443", "2001:db8::1"},
		{"IPv4WithoutPort", "192.0.2.1", "192.0.2.1"},
		{"IPv6WithoutPort", "2001:db8::1", "2001:db8::1"},
		{"Invalid", "bad:addr:port", "bad:addr:port"},
		{"Empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.addr
			// Заголовки прокси не должны влиять на ключ даже при пустом адресе.
			r.Header.Set("X-Forwarded-For", "198.51.100.1")
			r.Header.Set("X-Real-IP", "203.0.113.1")
			if got := IPKey(r); got != tc.want {
				t.Errorf("Для адреса %q получен ключ %q, ожидался %q", tc.addr, got, tc.want)
			}
		})
	}
}

func newMiddlewareLimiter(t *testing.T, limit int64) *KeyedLimiter {
	t.Helper()
	return newTestKeyedLimiter(t, func() Limiter {
		l, err := NewFixedWindow(limit, time.Hour)
		if err != nil {
			panic(err)
		}
		return l
	})
}

func serveKeyedRequest(h http.Handler, addr, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = addr
	r.Header.Set("X-Client-ID", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestKeyedMiddleware(t *testing.T) {
	const (
		a       = "192.0.2.1:1000"
		b       = "192.0.2.2:1000"
		allowed = http.StatusCreated
		denied  = http.StatusTooManyRequests
	)
	type request struct {
		addr, key string
		status    int
	}
	headerKey := func(r *http.Request) string { return r.Header.Get("X-Client-ID") }
	for _, tc := range []struct {
		name     string
		keyFunc  KeyFunc
		requests []request
	}{
		{"IndependentClients", IPKey, []request{{a, "", allowed}, {a, "", denied}, {b, "", allowed}, {b, "", denied}}},
		{"DifferentPorts", IPKey, []request{{a, "", allowed}, {"192.0.2.1:2000", "", denied}}},
		{"CustomKey", headerKey, []request{{a, "alice", allowed}, {a, "bob", allowed}, {b, "alice", denied}}},
		{"EmptyKey", headerKey, []request{{a, "", allowed}, {b, "", denied}, {a, "alice", allowed}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keyCalls, nextCalls := 0, 0
			h := KeyedMiddleware(newMiddlewareLimiter(t, 1), func(r *http.Request) string {
				keyCalls++
				return tc.keyFunc(r)
			})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalls++
				w.WriteHeader(allowed)
			}))
			for i, req := range tc.requests {
				keyCalls, nextCalls = 0, 0
				w := serveKeyedRequest(h, req.addr, req.key)
				if w.Code != req.status {
					t.Errorf("Запрос %d: получен статус %d, ожидался %d", i+1, w.Code, req.status)
				}
				if keyCalls != 1 {
					t.Errorf("Запрос %d: число вызовов KeyFunc %d, ожидался один", i+1, keyCalls)
				}
				wantCalls := 1
				if req.status == denied {
					wantCalls = 0
					const wantBody = "превышен лимит на запросы\n"
					if got := w.Body.String(); got != wantBody {
						t.Errorf("Запрос %d: тело ответа %q, ожидалось %q", i+1, got, wantBody)
					}
				}
				if nextCalls != wantCalls {
					t.Errorf("Запрос %d: число вызовов обработчика %d, ожидалось %d", i+1, nextCalls, wantCalls)
				}
			}
		})
	}
}

func TestKeyedMiddlewareWindowReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := KeyedMiddleware(newMiddlewareLimiter(t, 1), IPKey)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
		check := func(want int) {
			t.Helper()
			if got := serveKeyedRequest(h, "192.0.2.1:80", "").Code; got != want {
				t.Fatalf("Получен статус %d, ожидался %d", got, want)
			}
		}
		check(http.StatusOK)
		time.Sleep(time.Hour - time.Nanosecond)
		check(http.StatusTooManyRequests)
		time.Sleep(time.Nanosecond)
		check(http.StatusOK)
	})
}

func TestKeyedMiddlewarePanic(t *testing.T) {
	for _, tc := range []struct {
		name    string
		limiter *KeyedLimiter
		keyFunc KeyFunc
	}{
		{"NilLimiter", nil, IPKey}, {"NilKeyFunc", newMiddlewareLimiter(t, 1), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Ожидалась паника при создании middleware")
				}
			}()
			KeyedMiddleware(tc.limiter, tc.keyFunc)
		})
	}
}

func TestKeyedMiddlewareConcurrent(t *testing.T) {
	const limit, requests = 7, 32
	for _, tc := range []struct {
		name    string
		clients []string
	}{
		{"SingleClient", []string{"192.0.2.1:80"}},
		{"MultipleClients", []string{"192.0.2.1:80", "192.0.2.2:80", "[2001:db8::1]:80"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int64
			h := KeyedMiddleware(newMiddlewareLimiter(t, limit), IPKey)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}))
			type counts struct{ allowed, denied atomic.Int64 }
			results := make([]counts, len(tc.clients))
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i, addr := range tc.clients {
				for range requests {
					wg.Go(func() {
						<-start
						switch code := serveKeyedRequest(h, addr, "").Code; code {
						case http.StatusNoContent:
							results[i].allowed.Add(1)
						case http.StatusTooManyRequests:
							results[i].denied.Add(1)
						default:
							t.Errorf("Клиент %s: неожиданный статус %d", addr, code)
						}
					})
				}
			}
			close(start)
			wg.Wait()
			for i, addr := range tc.clients {
				a, d := results[i].allowed.Load(), results[i].denied.Load()
				if a != limit || d != requests-limit {
					t.Errorf("Клиент %s: разрешено %d, отклонено %d, ожидалось %d и %d", addr, a, d, limit, requests-limit)
				}
			}
			if got, want := calls.Load(), int64(limit*len(tc.clients)); got != want {
				t.Errorf("Число вызовов обработчика %d, ожидалось %d", got, want)
			}
		})
	}
}
