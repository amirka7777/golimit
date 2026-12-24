package golimit

import "reflect"

// Limiter определяет, можно ли пропустить очередной запрос.
// Для совместного использования в нескольких горутинах реализация
// должна поддерживать конкурентные вызовы Allow.
type Limiter interface {
	// Allow возвращает true, если запрос разрешён, и false при отказе.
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
