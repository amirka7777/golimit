package main

import (
	"fmt"
	"log"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	limiter, err := golimit.NewFixedWindow(3, 5*time.Second)
	if err != nil {
		log.Fatal(err)
	}

	for i := 1; i <= 5; i++ {
		fmt.Printf("Запрос %d: %t\n", i, limiter.Allow())
	}

	fmt.Println("Ожидаем 5 секунд")
	time.Sleep(5 * time.Second)

	fmt.Printf("Запрос 6: %t", limiter.Allow())

}
