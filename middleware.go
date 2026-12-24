package golimit

import (
	"net"
	"net/http"
)

// KeyFunc возвращает ключ клиента для запроса r. Запросы с одинаковым
// ключом делят один лимит. Функция должна допускать конкурентные вызовы.
type KeyFunc func(r *http.Request) string

// Middleware возвращает функцию, которая оборачивает HTTP-обработчик
// и применяет общий limiter ко всем запросам. Разрешённый запрос
// передаётся обработчику, при отказе клиент получает HTTP 429.
//
// Если передать обёртке nil вместо обработчика, первый разрешённый
// запрос вызовет панику.
//
// Middleware вызывает панику, если limiter равен nil, включая
// типизированный nil. При параллельной обработке запросов limiter
// должен поддерживать конкурентные вызовы Allow.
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

// KeyedMiddleware возвращает функцию, которая оборачивает HTTP-обработчик
// и проверяет лимит через limiter для ключа, полученного от keyFunc.
// Разрешённый запрос передаётся обработчику, при отказе клиент получает HTTP 429.
//
// Если передать обёртке nil вместо обработчика, первый разрешённый
// запрос вызовет панику.
//
// KeyedMiddleware вызывает панику, если limiter или keyFunc равны nil.
// При параллельной обработке запросов keyFunc вызывается конкурентно.
// При создании клиента возможна паника, описанная в [KeyedLimiter.Allow].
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

// IPKey возвращает часть адреса r.RemoteAddr без порта, выделенную
// функцией [net.SplitHostPort]. Поддерживает IPv4 и IPv6. Если адрес
// не удаётся разобрать, возвращает исходное значение r.RemoteAddr.
// IPKey не проверяет формат IP-адреса и не читает заголовки запроса.
// При r, равном nil, функция вызывает панику.
//
// При использовании reverse proxy функция может возвращать
// IP-адрес прокси-сервера вместо IP-адреса клиента.
//
// Для определения реального IP-адреса за доверенным прокси
// необходимо использовать собственную реализацию [KeyFunc].
func IPKey(r *http.Request) string {

	remoteAddr := r.RemoteAddr
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host

}
