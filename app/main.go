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

var StdOutRedirects = []string{">", "1>"}
var StdErrRedirects = []string{"2>"}
var StdOutAppend = []string{">>", "1>>"}
var StdErrAppend = []string{"2>>"}
var StdRedirects = append(StdOutRedirects, StdErrRedirects...)
var StdAppends = append(StdOutAppend, StdErrAppend...)
var StdOps = append(StdRedirects, StdAppends...)
var WindowsExecExts = []string{".exe", ".cmd", ".bat"}
var Quotes = []rune{SingleQuote, DoubleQuote}
var SingleQuote = '\''
var DoubleQuote = '"'
var Slash = '\\'
var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand, PwdCommand, CdCommand}

func main() {
	isNotBreak := true
	stdout := os.Stdout
	stderr := os.Stderr
	for isNotBreak {
		if os.Stdout != stdout {
			_ = os.Stdout.Close()
			os.Stdout = stdout
		}
		if os.Stderr != stderr {
			_ = os.Stderr.Close()
			os.Stderr = stderr
		}
		// shit begin
		fmt.Print("$ ")
		input, err := bufio.NewReader(os.Stdin).ReadString('\n')
		input = input[:len(input)-1]
		if err != nil {
			panic(err)
		}
		// setup command & token
		// tokens, _ := shlex.Split(input)
		tokens := tokenizer(input)
		if len(tokens) == 0 {
			continue
		}
		// setup per command and std shit
		command := tokens[0]
		var args []string
		var stdRedirectIdx = -1
		if len(tokens) > 1 {
			args = tokens[1:]
			for i, arg := range args {
				if slices.Contains(StdOps, arg) {
					stdRedirectIdx = i
					break
				}
			}
		}
		if stdRedirectIdx != -1 {
			var fileName = args[stdRedirectIdx+1]
			var stdOp = args[stdRedirectIdx]
			args = args[0:stdRedirectIdx]
			// change stdout to a file
			var file *os.File
			if slices.Contains(StdOutRedirects, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(0666))
				os.Stdout = file
			} else if slices.Contains(StdErrRedirects, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(0666))
				os.Stderr = file
			} else if slices.Contains(StdOutAppend, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.FileMode(0666))
				os.Stdout = file
			} else if slices.Contains(StdErrAppend, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.FileMode(0666))
				os.Stderr = file
			}
			if err != nil {
				panic(err)
			}
		}
		// start checking command section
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
		// this should be resolved using defer () by refactor all these shit into a method in for loop
		// at least split the parse token and eval command

	}
}

// QuoteState
//
//	UNQUOTED → SINGLE_QUOTED → UNQUOTED
//			 → DOUBLE_QUOTED → UNQUOTED
//			 → ESCAPED (backslash)
//	DOUBLE_QUOTED → ESCAPED_IN_DQ
type QuoteState = int

const (
	UnQuoteState QuoteState = iota
	SingleQuoteState
	DoubleQuoteState
	SlashedState
	SlashedInSQState
	SlashedInDQState
)

// tokenizer() help split input to token, shit work and pass, but rather use a library for it
// keep for reference
func tokenizer(input string) []string {
	if len(input) == 0 {
		return []string{}
	}
	buffer := make([]rune, 0, 32)
	result := make([]string, 0, 8)
	quoteState := UnQuoteState
	// _, char := range []rune(input)
	inputArray := []rune(input)
	for i := 0; i < len(inputArray); i++ {
		char := inputArray[i]
		// quote case
		if slices.Contains(Quotes, char) {
			switch {
			case char == SingleQuote && quoteState == UnQuoteState:
				quoteState = SingleQuoteState
			case char == SingleQuote && quoteState == SingleQuoteState:
				quoteState = UnQuoteState
			case char == SingleQuote && quoteState == DoubleQuoteState:
				buffer = append(buffer, char)
			case char == DoubleQuote && quoteState == UnQuoteState:
				quoteState = DoubleQuoteState
			case char == DoubleQuote && quoteState == DoubleQuoteState:
				quoteState = UnQuoteState
			case char == DoubleQuote && quoteState == SingleQuoteState:
				buffer = append(buffer, char)
			}
			continue
		}
		// slash state
		if char == Slash {
			curState := quoteState
			switch {
			case quoteState == UnQuoteState:
				quoteState = SlashedState
			case quoteState == SingleQuoteState:
				quoteState = SlashedInSQState
			case quoteState == DoubleQuoteState:
				quoteState = SlashedInDQState
			}
			switch quoteState {
			case SlashedState:
				{
					// swallow the next char if possible
					if i+1 < len(inputArray) {
						buffer = append(buffer, inputArray[i+1])
					}
					i = i + 1
					quoteState = curState
				}
			case SlashedInSQState:
				{
					buffer = append(buffer, char)
				}
			case SlashedInDQState:
				{
					specialChars := []rune{'"', '\\', '$', '`'}
					var nextChar rune
					if i+1 < len(inputArray) {
						nextChar = inputArray[i+1]
					}
					if nextChar != 0 && slices.Contains(specialChars, nextChar) {
						buffer = append(buffer, nextChar)
						i = i + 1
						if nextChar == '\\' && i+1 < len(inputArray) && inputArray[i+1] == 'n' {
							nextChar = inputArray[i+1]
							buffer = append(buffer, nextChar)
							i = i + 1
						}
					}
				}
			}
			quoteState = curState
			continue
		}
		if SPACE == char && quoteState == UnQuoteState {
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
	if quoteState != UnQuoteState {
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
