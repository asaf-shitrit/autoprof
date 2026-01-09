package main

import (
	"fmt"
	"math/rand"
	"time"
)

// HeavyWork represents a task that can be optimized by PGO
func HeavyWork(n int) int {
	res := 0
	for i := 0; i < n; i++ {
		res += process(i)
	}
	return res
}

// process is a small function that the compiler might inline better with PGO
func process(i int) int {
	if i%2 == 0 {
		return complexCalc(i)
	}
	return simpleCalc(i)
}

func complexCalc(i int) int {
	return i * rand.Intn(100)
}

func simpleCalc(i int) int {
	return i + 10
}

func main() {
	rand.Seed(time.Now().UnixNano())
	fmt.Println("Starting autoprof demo application...")
	result := HeavyWork(1000000)
	fmt.Printf("Result: %d\n", result)
}
