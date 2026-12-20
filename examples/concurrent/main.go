package main

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	limiter, err := golimit.NewFixedWindow(100, 1*time.Minute)
	if err != nil {
		log.Fatalln(err)
	}

	var wg sync.WaitGroup
	var allowed atomic.Int64

	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := limiter.Allow()
			if result {
				allowed.Add(1)
			}
		}()
	}

	wg.Wait()

	fmt.Println("Количество одобренных запросов: ", allowed.Load())

}
