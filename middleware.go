package golimit

import "net/http"

// Функция перехватывает HTTP-запрос и вызывает метод Allow для пропуска запроса
func Middleware(limiter Limiter) func(http.Handler) http.Handler {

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
