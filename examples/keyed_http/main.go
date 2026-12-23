package main

import (
	"log"
	"net/http"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	limiter, err := golimit.NewKeyedLimiter(func() golimit.Limiter {
		fw, err := golimit.NewFixedWindow(3, 10*time.Second)
		if err != nil {
			panic(err)
		}

		return fw
	}, golimit.WithCleanUp(30*time.Second, 5*time.Second))

	if err != nil {
		panic(err)
	}

	defer limiter.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Запрос успешно обработана!"))
	})
	rateLimit := golimit.KeyedMiddleware(limiter, golimit.IPKey)
	handler := rateLimit(mux)

	server := &http.Server{
		Addr:    ":8080",
		Handler: handler,
	}

	log.Println("сервер запущен по адресу: ", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Printf("Ошибка при запуске сервера: %v", err)
	}

}
