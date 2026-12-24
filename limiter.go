package golimit

import "reflect"

// Limiter - интерфейс для ограничения количества запросов
// Allow - метод, который отвечает за выполнение или блокировку очередного запроса
type Limiter interface {
	Allow() bool
}

// Метод проверки на nil для limiter
func isNilLimiter(limiter Limiter) bool {

	if limiter == nil {
		return true
	}

	value := reflect.ValueOf(limiter)
	switch value.Kind() {
	case reflect.Ptr, reflect.Chan, reflect.Map, reflect.Interface, reflect.Func, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}

}
