package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

const CommandNotFound = ": command not found"
const ExitCommand = "exit"

func main() {
	for {
		fmt.Print("$ ")
		input, err := bufio.NewReader(os.Stdin).ReadString('\n')
		input = input[:len(input)-1]
		if err != nil {
			panic(err)
		}
		if strings.EqualFold(input, ExitCommand) {
			os.Exit(0)
		}
		fmt.Println(input + CommandNotFound)
	}
}
