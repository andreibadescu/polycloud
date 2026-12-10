// Command sample is the go image's test module: it has no dependencies, so building it downloads nothing.
package main

import "fmt"

// Greeting returns the line the command prints.
func Greeting(name string) string {
	return fmt.Sprintf("hello, %s", name)
}

func main() {
	fmt.Println(Greeting("polycloud"))
}
