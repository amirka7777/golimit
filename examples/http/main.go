package main

import (
	"log"
	"net/http"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	limiter, err := golimit.NewFixedWindow(3, 10*time.Second)
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Запрос успешно обработан"))
	})

	rateLimitMiddleware := golimit.Middleware(limiter)

	server := &http.Server{
		Addr:    ":8080",
		Handler: rateLimitMiddleware(mux),
	}

	log.Println("Сервер запущен по адресу: ", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Ошибка при запуске сервера на адресе: %s (err: %v)", server.Addr, err)
	}

}
