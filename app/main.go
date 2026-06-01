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
const EchoCommand = "echo "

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
		// echo command
		if strings.HasPrefix(input, EchoCommand) {
			tobePrintedContent := input[len(EchoCommand)+1:]
			fmt.Println(tobePrintedContent)
			continue
		}
		fmt.Println(input + CommandNotFound)
	}
}
