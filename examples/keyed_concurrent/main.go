package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	var users []string = []string{"user1", "user2", "user3"}
	var allowed [3]atomic.Int64
	var wg sync.WaitGroup

	limiter, err := golimit.NewKeyedLimiter(func() golimit.Limiter {
		fw, err := golimit.NewFixedWindow(100, 1*time.Minute)
		if err != nil {
			panic(err)
		}

		return fw
	})

	if err != nil {
		panic(err)
	}

	for i := 0; i < 1000; i++ {
		for j := 0; j < 3; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if limiter.Allow(users[j]) {
					allowed[j].Add(1)
				}
			}()
		}
	}

	wg.Wait()

	for ind, user := range users {
		fmt.Printf("Для %s: Разрешено = %d, Отклонено = %d\n", user, allowed[ind].Load(), 1000-allowed[ind].Load())
	}

}
