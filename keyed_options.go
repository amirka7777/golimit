package golimit

import "time"

// KeyedOption настраивает переданный [KeyedLimiter] при его создании.
// При успехе опция возвращает nil, при ошибке прерывает создание лимитера.
type KeyedOption func(*KeyedLimiter) error

// WithCleanup возвращает опцию автоматического удаления неактивных клиентов.
//
// interval задаёт период проверки. При проверке удаляются записи,
// для которых с последнего вызова [KeyedLimiter.Allow] прошло не менее
// ttl. Отклонённые запросы тоже считаются обращениями. При следующем
// запросе для удалённого ключа создаётся новый лимитер.
//
// Если ttl или interval неположительны, при применении опции
// [NewKeyedLimiter] возвращает [ErrInvalidConfig].
//
// При использовании FixedWindow значение ttl должно быть
// не меньше размера временного окна лимитера.
// Иначе клиент может получить новый лимит преждевременно.
//
// Для других алгоритмов ttl необходимо выбирать с учётом
// особенностей их восстановления лимита.
func WithCleanup(ttl, interval time.Duration) KeyedOption {

	return func(k *KeyedLimiter) error {

		if ttl <= 0 || interval <= 0 {
			return ErrInvalidConfig
		}

		k.cleanupInterval = interval
		k.ttl = ttl
		return nil

	}

}
