package main

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

const MessageCommandNotFound = ": command not found"
const MessageIsBuiltInShellType = " is a shell builtin"
const MessageNotIsBuiltInShellType = ": not found"
const ExitCommand = "exit"
const EchoCommand = "echo"
const TypeCommand = "type"
const SPACE = " "

var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand}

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
		if strings.HasPrefix(input, EchoCommand+SPACE) {
			tobePrintedContent := input[len(EchoCommand)+1:]
			fmt.Println(tobePrintedContent)
			continue
		}
		// type command
		if strings.HasPrefix(input, TypeCommand+SPACE) {
			input = input[len(TypeCommand)+1:]
			isBuiltIn := slices.Contains(BuiltInCommands, input)
			if isBuiltIn {
				fmt.Println(input + MessageIsBuiltInShellType)
			} else {
				fmt.Println(input + MessageNotIsBuiltInShellType)
			}
			continue
		}
		fmt.Println(input + MessageCommandNotFound)
	}
}
