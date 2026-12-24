package golimit

import "time"

// // KeyedOption — функция настройки ограничителя клиентов
type KeyedOption func(*KeyedLimiter) error

// WithCleanup включает автоматическую очистку неактивных клиентов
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
