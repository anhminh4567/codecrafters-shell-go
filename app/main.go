package main

import (
	"bufio"
	"fmt"
	"os"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

const CommandNotFound = ": command not found"

func main() {
	// TODO: Uncomment the code below to pass the first stage
	var notBreak = true
	for notBreak {
		fmt.Print("$ ")
		input, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			panic(err)
		}
		fmt.Println(input[:len(input)-1] + CommandNotFound)

	}

}
