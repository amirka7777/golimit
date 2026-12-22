package main

import (
	"fmt"
	"time"

	"github.com/amirka7777/golimit"
)

func main() {

	limiter, err := golimit.NewKeyedLimiter(func() golimit.Limiter {
		fw, err := golimit.NewFixedWindow(3, 5*time.Second)
		if err != nil {
			panic(err)
		}

		return fw
	}, golimit.WithCleanUp(10*time.Second, time.Second))

	if err != nil {
		panic(err)
	}

	defer limiter.Close()

	limiter.Allow("user1")
	limiter.Allow("user2")
	limiter.Allow("user3")

	fmt.Printf("количество клиентов: %d\n", limiter.GetLen())
	time.Sleep(5 * time.Second)

	limiter.Allow("user1")

	fmt.Printf("количество клиентов: %d\n", limiter.GetLen())
	time.Sleep(6 * time.Second)

	fmt.Printf("количество клиентов: %d\n", limiter.GetLen())

	time.Sleep(6 * time.Second)
	fmt.Printf("количество клиентов: %d\n", limiter.GetLen())

}
