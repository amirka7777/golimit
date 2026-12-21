package main

import (
	"fmt"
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
	})

	if err != nil {
		panic(err)
	}

	for i := 0; i < 5; i++ {
		fmt.Printf("user_1.%d: %t\n", i+1, limiter.Allow("1"))
	}

	for i := 0; i < 5; i++ {
		fmt.Printf("user_2.%d: %t\n", i+1, limiter.Allow("2"))
	}

	time.Sleep(10 * time.Second)

	fmt.Printf("user_1: %t", limiter.Allow("1"))
	fmt.Printf("user_2: %t", limiter.Allow("2"))

}
