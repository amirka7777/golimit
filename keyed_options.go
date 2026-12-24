package golimit

import "time"

// // KeyedOption — функция настройки ограничителя клиентов
type KeyedOption func(*KeyedLimiter) error

// WithCleanup включает автоматическое удаление неактивных клиентов.
//
// ttl определяет максимальное время неактивности клиента,
// после которого он может быть удалён.
// interval определяет периодичность проверки клиентов.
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
