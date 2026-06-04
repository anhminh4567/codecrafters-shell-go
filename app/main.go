package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

const MessageCommandNotFound = ": command not found"
const MessageIsBuiltInShellType = " is a shell builtin"
const MessageNotIsBuiltInShellType = ": not found"
const MessageNoSuchDirectory = ": No such file or directory"
const ExitCommand = "exit"
const EchoCommand = "echo"
const TypeCommand = "type"
const PwdCommand = "pwd"
const CdCommand = "cd"
const SPACE = ' '
const (
	PATH                 = "PATH"
	PathSplitter         = os.PathListSeparator
	PathSeparator        = string(os.PathSeparator)
	CurrentUserDirectory = "~"
)

var WindowsExecExts = []string{".exe", ".cmd", ".bat"}
var Quotes = []rune{'\'', '"'}
var SingleQuote = '\''
var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand, PwdCommand, CdCommand}

func main() {
	isNotBreak := true
	for isNotBreak {
		fmt.Print("$ ")
		input, err := bufio.NewReader(os.Stdin).ReadString('\n')
		input = input[:len(input)-1]
		if err != nil {
			panic(err)
		}
		// setup command & token
		// tokens, _ := shlex.Split(input)
		tokens := tokenizer(input)
		command := tokens[0]
		var args []string
		if len(tokens) > 1 {
			args = tokens[1:]
		}
		if strings.EqualFold(command, ExitCommand) {
			os.Exit(0)
		}
		// echo command
		if strings.HasPrefix(command, EchoCommand) {
			tobePrintedContent := strings.Join(args, " ")
			fmt.Println(tobePrintedContent)
			continue
		}
		// pwd command
		if strings.HasPrefix(command, PwdCommand) {
			wd, _ := os.Getwd()
			fmt.Println(wd)
			continue
		}
		// cd command
		if strings.HasPrefix(command, CdCommand) {
			if args[0] == "~" {
				home, err := os.UserHomeDir()
				if err != nil {
					fmt.Println("Error getting user home directory. Do nothing")
				} else {
					_ = os.Chdir(home)
					continue
				}
			}
			err = os.Chdir(args[0])
			if err != nil {
				fmt.Println(command + ": " + args[0] + MessageNoSuchDirectory)
			}
			continue
		}
		// type command
		if strings.HasPrefix(command, TypeCommand) {
			tobeCheckCommand := args[0]
			isBuiltIn := slices.Contains(BuiltInCommands, tobeCheckCommand)
			if isBuiltIn {
				fmt.Println(tobeCheckCommand + MessageIsBuiltInShellType)
			} else if path, err := exec.LookPath(tobeCheckCommand); err != nil {
				fmt.Println(tobeCheckCommand + MessageNotIsBuiltInShellType)
			} else {
				fmt.Println(tobeCheckCommand + " is " + path)
			}
			continue
		}
		if _, err := exec.LookPath(command); err == nil {
			cmd := exec.Command(command, args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			_ = cmd.Run()
			continue
		}
		fmt.Println(command + MessageCommandNotFound)
	}
}

// tokenizer() help split input to token, shit work and pass, but rather use a library for it
// keep for reference
func tokenizer(input string) []string {
	if len(input) == 0 {
		return []string{}
	}
	buffer := make([]rune, 0, 32)
	result := make([]string, 0, 8)
	isQuoteOpen := false
	isDoubleQuote := false
	for _, char := range []rune(input) {
		if slices.Contains(Quotes, char) {
			if isQuoteOpen {
				if (char == SingleQuote) && isDoubleQuote {
					buffer = append(buffer, char)
				} else {
					// close quote
					isQuoteOpen = false
				}
			} else {
				isQuoteOpen = true
				if char == SingleQuote {
					isDoubleQuote = false
				} else {
					isDoubleQuote = true
				}
			}
			continue
		}
		if SPACE == char && !isQuoteOpen {
			if len(buffer) > 0 {
				flushBuffer(&buffer, &result)
			}
			continue
		}
		buffer = append(buffer, char)
	}
	// flush again if any still there
	if len(buffer) > 0 {
		flushBuffer(&buffer, &result)
	}
	if isQuoteOpen {
		fmt.Println("Error: unclosed quote in input. fail for now, still dunno how to handle it")
	}
	return result
}

// flushBuffer to push buffer text to result and clear it
func flushBuffer(buffer *[]rune, result *[]string) {
	text := string(*buffer)
	*buffer = (*buffer)[:0]
	*result = append(*result, text)
}

// fun implementation shit
//func checkCommandExist(command string) (string, error) {
//	paths := getSplitPath()
//	for _, path := range paths {
//		exist, absPath := isCommandPathExe(path, command)
//		if exist {
//			return absPath, nil
//		}
//	}
//	return "", errors.New("command not exist on path")
//}
//
//func isCommandPathExe(path string, command string) (bool, string) {
//	entries, err := os.ReadDir(path)
//	if err != nil {
//		//fmt.Println("skip due to not being able to open dir, can be stale path: " + path)
//		return false, ""
//	}
//	for _, entry := range entries {
//		if !entry.IsDir() {
//			if runtime.GOOS == "windows" {
//				// this for window, fuk window
//				ext := filepath.Ext(entry.Name()) // includes the dot: ".exe"
//				nameWithoutExt := strings.TrimSuffix(entry.Name(), ext)
//				if strings.EqualFold(nameWithoutExt, command) && slices.Contains(WindowsExecExts, strings.ToLower(ext)) {
//					return true, path + PathSeparator + entry.Name()
//				}
//			} else {
//				// this for submission
//				fileInfo, _ := entry.Info()
//				isAllowExecute := fileInfo.Mode().Perm()&0111 != 0
//				if isAllowExecute == false {
//					return false, ""
//				}
//				if entry.Name() == command {
//					return true, path + PathSeparator + entry.Name()
//				}
//			}
//		}
//	}
//	return false, ""
//}
//func getSplitPath() []string {
//	return slices.DeleteFunc(strings.Split(os.Getenv(PATH), string(PathSplitter)), removeEmptyEntry)
//}
//func removeEmptyEntry(s string) bool {
//	return s == ""
//}
