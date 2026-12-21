package golimit

// Limiter - интерфейс для ограничения количества запросов
// Allow - метод, который отвечает за выполнение или блокировку очередного запроса
type Limiter interface {
	Allow() bool
}
