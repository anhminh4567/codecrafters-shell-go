package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
const (
	PATH          = "PATH"
	PathSplitter  = os.PathListSeparator
	PathSeparator = string(os.PathSeparator)
)

var WindowsExecExts = []string{".exe", ".cmd", ".bat"}

var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand}

func main() {
	isNotBreak := true
	for isNotBreak {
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
				continue
			}
			path, err := checkCommandExist(input)
			if err != nil {
				fmt.Println(input + MessageNotIsBuiltInShellType)
			} else {
				fmt.Println(input + " is " + path)
			}
			continue
		}
		fmt.Println(input + MessageCommandNotFound)
	}
}
func checkCommandExist(command string) (string, error) {
	paths := getSplitPath()
	for _, path := range paths {
		exist, absPath := isCommandPathExe(path, command)
		if exist {
			return absPath, nil
		}
	}
	return "", errors.New("command not exist on path")
}

func isCommandPathExe(path string, command string) (bool, string) {
	entries, err := os.ReadDir(path)
	if err != nil {
		//fmt.Println("skip due to not being able to open dir, can be stale path: " + path)
		return false, ""
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if runtime.GOOS == "windows" {
				// this for window, fuk window
				ext := filepath.Ext(entry.Name()) // includes the dot: ".exe"
				nameWithoutExt := strings.TrimSuffix(entry.Name(), ext)
				if strings.EqualFold(nameWithoutExt, command) && slices.Contains(WindowsExecExts, strings.ToLower(ext)) {
					return true, path + PathSeparator + entry.Name()
				}
			} else {
				// this for submission
				fileInfo, _ := entry.Info()
				isAllowExecute := fileInfo.Mode().Perm()&0111 != 0
				if isAllowExecute == false {
					return false, ""
				}
				if entry.Name() == command {
					return true, path + PathSeparator + entry.Name()
				}
			}
		}
	}
	return false, ""
}
func getSplitPath() []string {
	return slices.DeleteFunc(strings.Split(os.Getenv(PATH), string(PathSplitter)), removeEmptyEntry)
}
func removeEmptyEntry(s string) bool {
	return s == ""
}
