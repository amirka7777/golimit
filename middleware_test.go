package golimit_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/amirka7777/golimit"
)

type limiterStub func() bool

func (allow limiterStub) Allow() bool { return allow() }

func requestStatus(handler http.Handler) int {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	return recorder.Code
}

func TestMiddlewareNilLimiter(t *testing.T) {
	for _, tc := range []struct {
		name    string
		limiter golimit.Limiter
	}{
		{"nil", nil},
		{"typed_nil", (*golimit.FixedWindow)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Ожидалась паника при создании Middleware с пустым лимитером")
				}
			}()
			golimit.Middleware(tc.limiter)
		})
	}
}

func TestMiddlewareAllowedResponse(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/items", nil)
	recorder := httptest.NewRecorder()
	calls := 0
	handler := golimit.Middleware(newLimiter(t, 1, time.Hour))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r != req {
			t.Error("Обработчик получил другой запрос")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "/items/42")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id":42}`))
	}))
	handler.ServeHTTP(recorder, req)
	if calls != 1 {
		t.Fatalf("Ожидался один вызов обработчика, получено %d", calls)
	}
	response := recorder.Result()
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Errorf("Ожидался статус 201, получен %d", response.StatusCode)
	}
	if body := recorder.Body.String(); body != `{"id":42}` {
		t.Errorf("Неожиданное тело ответа %q", body)
	}
	for key, want := range map[string]string{"Content-Type": "application/json", "Location": "/items/42"} {
		if got := response.Header.Get(key); got != want {
			t.Errorf("Заголовок %s должен быть %q, получено %q", key, want, got)
		}
	}
}

func TestMiddlewareLimitAndReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const window = time.Second
		calls := 0
		handler := golimit.Middleware(newLimiter(t, 1, window))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusNoContent)
		}))
		check := func(wantStatus, wantCalls int) {
			t.Helper()
			if got := requestStatus(handler); got != wantStatus {
				t.Errorf("Ожидался статус %d, получен %d", wantStatus, got)
			}
			if calls != wantCalls {
				t.Fatalf("Ожидалось вызовов обработчика %d, получено %d", wantCalls, calls)
			}
		}
		check(http.StatusNoContent, 1)
		// Виртуальное время позволяет проверить обе стороны границы окна.
		time.Sleep(window - time.Nanosecond)
		check(http.StatusTooManyRequests, 1)
		time.Sleep(time.Nanosecond)
		check(http.StatusNoContent, 2)
	})
}

func TestMiddlewareConcurrentRequests(t *testing.T) {
	const limit, requests = 10, 100
	var calls atomic.Int64
	handler := golimit.Middleware(newLimiter(t, limit, time.Hour))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	start := make(chan struct{})
	statuses := make(chan int, requests)
	var group sync.WaitGroup
	for range requests {
		group.Go(func() {
			<-start
			statuses <- requestStatus(handler)
		})
	}
	close(start)
	group.Wait()
	close(statuses)
	counts := make(map[int]int)
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusNoContent] != limit || counts[http.StatusTooManyRequests] != requests-limit {
		t.Errorf("Ожидалось %d ответов 204 и %d ответов 429, распределение статусов %v", limit, requests-limit, counts)
	}
	if got := calls.Load(); got != limit {
		t.Errorf("Ожидалось вызовов обработчика %d, получено %d", limit, got)
	}
}

func TestMiddlewareCustomLimiter(t *testing.T) {
	calls := 0
	limiter := limiterStub(func() bool {
		calls++
		return calls == 2
	})
	handler := golimit.Middleware(limiter)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	for i, want := range []int{http.StatusTooManyRequests, http.StatusAccepted, http.StatusTooManyRequests} {
		if got := requestStatus(handler); got != want {
			t.Errorf("Запрос №%d, ожидался статус %d, получен %d", i+1, want, got)
		}
		if calls != i+1 {
			t.Fatalf("После запроса №%d число вызовов Allow равно %d", i+1, calls)
		}
	}
}
