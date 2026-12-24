# golimit

[![Go 1.25.0 или новее](https://img.shields.io/badge/Go-1.25.0%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/dl/)
[![Go Report Card](https://goreportcard.com/badge/github.com/amirka7777/golimit)](https://goreportcard.com/report/github.com/amirka7777/golimit)
[![Go Reference](https://pkg.go.dev/badge/github.com/amirka7777/golimit.svg)](https://pkg.go.dev/github.com/amirka7777/golimit)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**golimit** ограничивает число запросов за заданное время в пределах одного Go-процесса. Можно задать общий лимит для сервиса или отдельный для каждого клиента.

## Возможности

- Алгоритм фиксированного окна (Fixed Window).
- Безопасная работа из нескольких горутин.
- Независимые лимиты по ключам с автоматическим удалением неактивных клиентов по TTL.
- Обёртки для обработчиков `net/http` с ответом `429 Too Many Requests` при превышении лимита.
- Определение клиента по IP-адресу или собственной функции.
- Только стандартная библиотека Go, без внешних зависимостей.

## Требования и установка

Требуется **Go 1.25.0 или новее**. Выполните в каталоге своего Go-модуля:

```sh
go get github.com/amirka7777/golimit
```

Первый релиз `v0.1.0` ещё не опубликован. Пока нет тегов версий, Go использует псевдоверсию на основе коммита из основной ветки доступного репозитория.

## Быстрый старт

`FixedWindow` разрешает заданное число запросов за окно. В этом примере первые два вызова проходят, третий получает отказ. Каждый пример ниже можно запускать отдельно.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {
	limiter, err := golimit.NewFixedWindow(2, time.Minute)
	if err != nil {
		log.Fatal(err)
	}

	for range 3 {
		fmt.Println(limiter.Allow()) // true, true, false
	}
}
```

Первое окно начинается при создании лимитера. Первый запрос после истечения окна открывает новое окно и учитывается в нём. Вблизи границы двух окон за короткое время могут пройти два полных лимита.

## Общий лимит для HTTP

Создайте лимитер один раз при запуске сервера. Все запросы к обёрнутому обработчику делят 100 разрешений в минуту. При отказе `Middleware` возвращает HTTP 429 без вызова обработчика.

```go
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {
	limiter, err := golimit.NewFixedWindow(100, time.Minute)
	if err != nil {
		log.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	log.Fatal(http.ListenAndServe("localhost:8080", golimit.Middleware(limiter)(handler)))
}
```

## Независимые лимиты с KeyedLimiter

Для каждого нового ключа `KeyedLimiter` вызывает фабрику. Исчерпание лимита одного клиента не влияет на остальных.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {
	clients, err := golimit.NewKeyedLimiter(func() golimit.Limiter {
		window, err := golimit.NewFixedWindow(1, time.Minute)
		if err != nil {
			panic(err)
		}
		return window
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(clients.Allow("alice")) // true
	fmt.Println(clients.Allow("alice")) // false
	fmt.Println(clients.Allow("bob"))   // true
}
```

## Автоматическая очистка с WithCleanup

Здесь фоновая горутина проверяет клиентов каждые 30 секунд. Запись можно удалить после пяти минут без обращений. Даже отклонённый запрос обновляет время последнего обращения.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {
	factory := func() golimit.Limiter {
		window, err := golimit.NewFixedWindow(10, time.Minute)
		if err != nil {
			panic(err)
		}
		return window
	}

	clients, err := golimit.NewKeyedLimiter(factory,
		golimit.WithCleanup(5*time.Minute, 30*time.Second))
	if err != nil {
		log.Fatal(err)
	}
	defer clients.Close()

	fmt.Println(clients.Allow("alice")) // true
	fmt.Println(clients.GetLen())       // 1
}
```

В [примере с ожиданием очистки](examples/keyed_cleanup/main.go) можно проследить, как меняется число записей.

## HTTP-лимит по IP-адресу

`KeyedMiddleware` вычисляет ключ для каждого запроса. С функцией `IPKey` подключения с одного IP-адреса делят лимит независимо от порта.

```go
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {
	clients, err := golimit.NewKeyedLimiter(func() golimit.Limiter {
		window, err := golimit.NewFixedWindow(60, time.Minute)
		if err != nil {
			panic(err)
		}
		return window
	}, golimit.WithCleanup(5*time.Minute, time.Minute))
	if err != nil {
		log.Fatal(err)
	}
	defer clients.Close()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	wrap := golimit.KeyedMiddleware(clients, golimit.IPKey)
	if err := http.ListenAndServe("localhost:8080", wrap(handler)); err != nil {
		log.Print(err)
	}
}
```

## Собственная KeyFunc

Чтобы ограничивать запросы по пользователю, передайте в `KeyedMiddleware` функцию вместо `golimit.IPKey`. В примере идентификатор берётся из контекста запроса после аутентификации. Для гостей используется IP-адрес. Префиксы разделяют ключи пользователей и гостей.

```go
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/amirka7777/golimit"
)

type userIDKey struct{}

func clientKey(r *http.Request) string {
	if id, ok := r.Context().Value(userIDKey{}).(string); ok && id != "" {
		return "user:" + id
	}
	return "ip:" + golimit.IPKey(r)
}

func main() {
	var key golimit.KeyFunc = clientKey
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := context.WithValue(r.Context(), userIDKey{}, "42")
	fmt.Println(key(r.WithContext(ctx))) // user:42
}
```

Аутентификация должна выполняться до проверки лимита. Не доверяйте идентификатору, который клиент может произвольно менять.

## Публичный API

| Идентификатор | Назначение |
| --- | --- |
| `Limiter` | Интерфейс с методом `Allow() bool`. Значение `true` разрешает запрос. |
| `NewFixedWindow(limit, windowSize)` | Возвращает `*FixedWindow` и ошибку. Лимит и длительность окна должны быть положительными. |
| `(*FixedWindow).Allow()` | Проверяет общий лимит и учитывает разрешённый запрос. |
| `NewKeyedLimiter(factory, opts...)` | Возвращает `*KeyedLimiter` и ошибку. Применяет опции по порядку. |
| `(*KeyedLimiter).Allow(key)` | Проверяет лимит для строки `key`, при необходимости создаёт запись. |
| `(*KeyedLimiter).GetLen()` | Возвращает число хранимых ключей, включая записи, ожидающие удаления. |
| `(*KeyedLimiter).Close()` | Останавливает фоновую очистку и ждёт завершения горутины. |
| `KeyedOption` | Функция настройки `func(*KeyedLimiter) error`. |
| `WithCleanup(ttl, interval)` | Возвращает опцию очистки. Оба аргумента имеют тип `time.Duration` и должны быть положительными. |
| `Middleware(limiter)` | Возвращает обёртку для `http.Handler` с общим лимитом. |
| `KeyedMiddleware(limiter, keyFunc)` | Возвращает обёртку для `http.Handler` с лимитом по ключу. |
| `KeyFunc` | Функция определения ключа `func(*http.Request) string`. |
| `IPKey(r)` | Извлекает адрес из `r.RemoteAddr` без порта. При ошибке разбора возвращает исходную строку. |
| `ErrInvalidConfig` | Ошибка при недопустимых числовых параметрах, фабрике или опции со значением `nil`. |

Полные сигнатуры и документация доступны локально через `go doc -all` в корне репозитория.

## Особенности и ограничения

- **TTL и окно.** Для `FixedWindow` выбирайте TTL не меньше длительности окна. После удаления записи клиент получает новый лимит и при слишком коротком TTL может исчерпать его повторно в пределах исходного окна.
- **Обратный прокси (reverse proxy).** `IPKey` не читает заголовки и может вернуть адрес прокси для всех клиентов. Используйте собственную `KeyFunc`, которая учитывает заголовки только от доверенных прокси.
- **Размер карты.** Без очистки карта растёт с каждым новым ключом. TTL удаляет неактивные записи, но не ограничивает число активных ключей.
- **Фабрика.** Возвращайте новый независимый лимитер при каждом вызове. Возврат `nil`, включая типизированный `nil`, вызывает панику при создании записи. Фабрика выполняется под блокировкой и не должна вызывать методы своего `KeyedLimiter`.
- **Завершение работы.** При включённой очистке вызывайте `Close`. Повторные и конкурентные вызовы безопасны. Записи сохраняются, а `Allow` продолжает работать для существующих и новых ключей.
- **Конкурентный доступ.** Не копируйте лимитеры после начала работы. В HTTP-обработчиках пользовательские `Limiter` и `KeyFunc` должны поддерживать параллельные вызовы. Передача `nil` вместо лимитера или функции ключа в HTTP-обёртки вызывает панику.
- **Хранение состояния.** Счётчики живут в памяти экземпляра лимитера и теряются при перезапуске. У процессов и реплик независимые лимиты.

## Производительность

Один прогон на **Go 1.27.1**, Linux/amd64, Intel Core i5-13420H (13-е поколение), `GOMAXPROCS=12`. Результаты зависят от оборудования и нагрузки. В названиях опущены префикс `Benchmark` и суффикс `-12`.

| Сценарий | нс/операцию | байт/операцию | выделений памяти/операцию |
| --- | ---: | ---: | ---: |
| `KeyedLimiterAllowAllowed` | 98.96 | 0 | 0 |
| `KeyedLimiterAllowRejected` | 97.19 | 0 | 0 |
| `KeyedLimiterAllowParallel/clients=1` | 268.5 | 0 | 0 |
| `KeyedLimiterAllowParallel/clients=10` | 104.8 | 0 | 0 |
| `KeyedLimiterAllowParallel/clients=100` | 78.16 | 0 | 0 |
| `KeyedLimiterAllowParallel/clients=1000` | 71.47 | 0 | 0 |
| `KeyedLimiterAllowParallelTTL` | 71.67 | 0 | 0 |
| `KeyedLimiterNewClient` | 439.8 | 218 | 2 |
| `KeyedLimiterGetLen` | 13.31 | 0 | 0 |
| `KeyedLimiterCleanup/entries=100` | 6924 | 0 | 0 |
| `KeyedLimiterCleanup/entries=1000` | 71845 | 0 | 0 |
| `KeyedLimiterCleanup/entries=10000` | 753141 | 0 | 0 |
| `FixedWindowAllowAllowed` | 42.42 | 0 | 0 |
| `FixedWindowAllowRejected` | 44.23 | 0 | 0 |
| `FixedWindowAllowParallel` | 196.1 | 0 | 0 |

В `KeyedLimiterCleanup` одна операция удаляет все указанные записи из одной карты. Подготовка карты исключена из замера. В `KeyedLimiterAllowParallelTTL` используются 1000 активных ключей и фоновая проверка каждую миллисекунду.

## Запуск тестов и бенчмарков

В корне репозитория выполните:

```sh
go test -v ./...
go test -race ./...
go test -cover ./...
go vet ./...
go test -run='^$' -bench=. -benchmem ./...
```

## Структура проекта

| Путь | Содержимое |
| --- | --- |
| [doc.go](doc.go) | Документация пакета |
| [limiter.go](limiter.go) | Интерфейс лимитера |
| [fixed_window.go](fixed_window.go) | Алгоритм фиксированного окна |
| [keyed_limiter.go](keyed_limiter.go), [keyed_options.go](keyed_options.go) | Клиентские ключи, опции и очистка |
| [middleware.go](middleware.go) | HTTP-обёртки и определение ключа |
| `*_test.go`, `*_bench_test.go` | Тесты и бенчмарки |
| [examples/](examples/) | Запускаемые примеры, включая [конкурентный доступ](examples/keyed_concurrent/main.go) и [HTTP-сервер](examples/keyed_http/main.go) |

## Планы развития

В будущих версиях планируется добавить:

- Скользящее окно (Sliding Window).
- Алгоритм маркерного ведра (Token Bucket).
- Алгоритм протекающего ведра (Leaky Bucket).
- Распределённое ограничение запросов через Redis.

## Лицензия

Проект распространяется под лицензией MIT.
Подробнее в файле [LICENSE](LICENSE).