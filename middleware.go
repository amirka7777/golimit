package golimit

import (
	"net"
	"net/http"
)

// Возвращает ключ для идентификации клиента
type KeyFunc func(r *http.Request) string

// Функция перехватывает HTTP-запрос и вызывает метод Allow для пропуска запроса
func Middleware(limiter Limiter) func(http.Handler) http.Handler {

	if isNilLimiter(limiter) {
		panic("limiter не может быть nil")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			if !limiter.Allow() {
				http.Error(w, "превышен лимит на запросы", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)

		})
	}

}

func KeyedMiddleware(limiter *KeyedLimiter, keyFunc KeyFunc) func(http.Handler) http.Handler {

	if limiter == nil || keyFunc == nil {
		panic("limiter и KeyFunc не могут быть nil")
	}

	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			key := keyFunc(r)
			if !limiter.Allow(key) {
				http.Error(w, "превышен лимит на запросы", http.StatusTooManyRequests)
				return
			}

			h.ServeHTTP(w, r)

		})
	}

}

// Функция для возврата IP адреса клиента
func IPKey(r *http.Request) string {

	remoteAddr := r.RemoteAddr
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host

}
