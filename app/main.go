package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/codecrafters-io/shell-starter-go/app/KeyStroke"
	"github.com/codecrafters-io/shell-starter-go/app/ShellSpecialCode"
	"golang.org/x/term"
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

var MyShellBuiltinCommands = []string{ExitCommand, TypeCommand, PwdCommand, CdCommand, EchoCommand}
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
var CompleteCommand = "complete"
var JobsCommand = "jobs"
var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand, PwdCommand, CdCommand, CompleteCommand, JobsCommand}
var BuiltInAutoCompleteCommandMap = map[string]string{
	"echo":     EchoCommand + string(SPACE),
	"exit":     ExitCommand + string(SPACE),
	"pwd":      PwdCommand + string(SPACE),
	"cd":       CdCommand + string(SPACE),
	"type":     TypeCommand + string(SPACE),
	"complete": CompleteCommand + string(SPACE),
	"jobs":     JobsCommand + string(SPACE),
}
var AutoCompleteCommandMap = make(map[string]string)
var CompletionRegistry = make(map[string]string) // command -> script path
var stdout = os.Stdout
var stderr = os.Stderr
var IsTabPressed = false
var GlobalJobCounter = 0
var GlobalJobs = make(map[string]*Job)

func init() {
	// setup autoComplete map
	executablePaths := getSplitPath()
	commandPathMap, err := getCommandPathMap(executablePaths)
	if err != nil {
		panic("error getting command path map: " + err.Error())
	}
	allCommands := make(map[string]string)
	maps.Copy(allCommands, commandPathMap)
	maps.Copy(allCommands, BuiltInAutoCompleteCommandMap)
	maps.Copy(AutoCompleteCommandMap, allCommands)
}

func main() {
	//isNotBreak := true
	defer ResetStd()
	for {
		RefreshGlobalJobCounter()
		ResetStd()
		Run()
		CheckBackgroundJobs()
	}
}

func RefreshGlobalJobCounter() {
	if len(GlobalJobs) == 0 {
		GlobalJobCounter = 0
	}
}

func CheckBackgroundJobs() {
	_ = _printAndDeleteDoneJob(true)
}

func Run() {
	// shit begin
	input, err := ReadInputs()
	// setup command & token
	// tokens, _ := shlex.Split(input)
	tokens := tokenizer(input)
	if len(tokens) == 0 {
		return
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
		//fmt.Fprintf(stderr, "DEBUG: stdOp=%q fileName=%q\n", stdOp, fileName)
	}
	var isBackground = false
	if len(args) > 0 && args[len(args)-1] == "&" {
		isBackground = true
		args = args[:len(args)-1]
	}
	// start checking command section
	if isBackground {
		cmd := exec.Command(command, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err = cmd.Start()
		if err == nil {
			GlobalJobCounter++
			job := Job{
				ID:       GlobalJobCounter,
				Command:  strings.Join(append([]string{command}, args...), " ") + " &",
				Pid:      cmd.Process.Pid,
				Status:   Running,
				InitDate: time.Now(),
			}
			jobId := strconv.Itoa(GlobalJobCounter)
			GlobalJobs[jobId] = &job
			fmt.Printf("[%d] %d\n", GlobalJobCounter, cmd.Process.Pid)
			go func(jobKey string) {
				err := cmd.Wait()
				if j, ok := GlobalJobs[jobKey]; ok {
					if err != nil {
						j.Status = Error
					} else {
						j.Status = Done
					}
				}
			}(jobId)
		}
		return
	} else {
		err = _matchCommands(command, args)
	}

}

func _matchCommands(command string, args []string) error {
	if strings.EqualFold(command, ExitCommand) {
		os.Exit(0)
	}
	// replace with the actual command, codecrafter use more complex case
	// like -ne , etc, this is not enough
	// echo command
	if strings.HasPrefix(command, EchoCommand) {
		tobePrintedContent := strings.Join(args, " ")
		fmt.Println(tobePrintedContent)
		return nil
	}
	// pwd command
	if strings.HasPrefix(command, PwdCommand) {
		wd, _ := os.Getwd()
		fmt.Println(wd)
		return nil
	}
	// cd command
	if strings.HasPrefix(command, CdCommand) {
		if args[0] == "~" {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Println("Error getting user home directory. Do nothing")
			} else {
				_ = os.Chdir(home)
				return nil
			}
		}
		err := os.Chdir(args[0])
		if err != nil {
			fmt.Println(command + ": " + args[0] + MessageNoSuchDirectory)
		}
		return nil
	}

	// complete command
	if strings.HasPrefix(command, CompleteCommand) {
		for i, arg := range args {
			if arg == "-r" {
				if i+1 < len(args) {
					cmdName := args[i+1]
					delete(CompletionRegistry, cmdName)
				}
				return nil
			}
			if arg == "-C" {
				if i+2 < len(args) {
					script := args[i+1]
					cmdName := args[i+2]
					CompletionRegistry[cmdName] = script
				}
				return nil
			}
			if arg == "-p" {
				if i+1 < len(args) {
					cmdName := args[i+1]
					if script, ok := CompletionRegistry[cmdName]; ok {
						fmt.Printf("complete -C '%s' %s\n", script, cmdName)
					} else {
						fmt.Fprintf(os.Stderr, "complete: %s: no completion specification\n", cmdName)
					}
				} else {
					//fmt.Fprintln(os.Stderr, "complete: usage error: -p requires a command name")
				}
				return nil
			}
		}
	}
	// jobs command
	if strings.HasPrefix(command, JobsCommand) {
		err := _printAndDeleteDoneJob(false)
		if err != nil {
			return err
		}

		return nil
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
		return nil
	}
	if _, err := exec.LookPath(command); err == nil {
		cmd := exec.Command(command, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
		return nil
	}
	fmt.Println(command + MessageCommandNotFound)
	return nil
	// this should be resolved using defer () by refactor all these shit into a method in for loop
	// at least split the parse token and eval command
}

func _printAndDeleteDoneJob(onlyDisplayDoneJobs bool) error {
	var firstMostRecentJob *Job
	var secondMostRecentJob *Job
	jobArray := slices.Collect(maps.Values(GlobalJobs))
	if len(jobArray) == 0 {
		return nil
	}
	firstMostRecentJob = slices.MaxFunc(jobArray, func(a, b *Job) int {
		return a.InitDate.UTC().Nanosecond() - b.InitDate.UTC().Nanosecond()
	})
	if firstMostRecentJob != nil {
		remainingJobs := slices.DeleteFunc(jobArray, func(job *Job) bool {
			return job.ID == firstMostRecentJob.ID
		})
		if len(remainingJobs) > 0 {
			secondMostRecentJob = slices.MaxFunc(remainingJobs, func(a, b *Job) int {
				return a.InitDate.UTC().Nanosecond() - b.InitDate.UTC().Nanosecond()
			})
		}
	}

	for _, job := range slices.SortedFunc(maps.Values(GlobalJobs), func(a, b *Job) int {
		return a.InitDate.UTC().Nanosecond() - b.InitDate.UTC().Nanosecond()
	}) {
		if job.Status == Done {
			delete(GlobalJobs, strconv.Itoa(job.ID))
		}
		if onlyDisplayDoneJobs && job.Status != Done {
			continue
		}
		displayCmd := job.Command
		if job.Status == Done {
			displayCmd = strings.TrimSuffix(displayCmd, " &")
		}
		if job.ID == firstMostRecentJob.ID {
			fmt.Fprintf(os.Stdout, "[%s]+  %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
		} else if secondMostRecentJob != nil && job.ID == secondMostRecentJob.ID {
			fmt.Fprintf(os.Stdout, "[%s]-  %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
		} else {
			fmt.Fprintf(os.Stdout, "[%s]   %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
		}

	}
	return nil
}

// TODO: this shit need sum terminal raw byte process
func ReadInputs() (string, error) {
	fmt.Print("$ ")
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		//fmt.Println("not a shell, but do it anyway")
		panic("error not a terminal")
		// old implmenetation
		//input, err := bufio.NewReader(os.Stdin).ReadString('\n')
		//input = input[:len(input)-1]
		//if err != nil {
		//	panic(err)
		//}
		//return input, nil
	}

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	// restore on return
	defer func(fd int, oldState *term.State) {
		err = term.Restore(fd, oldState)
		if err != nil {
			panic("error restoring terminal state")
		}
	}(int(os.Stdin.Fd()), oldState)
	// buffer size =1 since each key stroke is 1 byte (maybe)
	buffer := make([]byte, 1)
	strBuilder := strings.Builder{}
	for {
		_, err := os.Stdin.Read(buffer)
		if err != nil {
			panic("error reading stdin")
		}
		stroke := int(buffer[0])
		switch stroke {
		case KeyStroke.TAB:
			curValue := strBuilder.String()
			if curValue == "" {
				fmt.Print(ShellSpecialCode.BellChar)
				IsTabPressed = false
				_printUserInput(strBuilder.String())
				continue // skip to next keystroke
			}

			lastSpaceIdx := strings.LastIndex(curValue, string(SPACE))
			isCommandCompletion := lastSpaceIdx == -1

			if !isCommandCompletion {
				firstSpaceIdx := strings.Index(curValue, string(SPACE))
				command := curValue[:firstSpaceIdx]
				// Completion registry match -> not a file match -> a script complete match
				if script, ok := CompletionRegistry[command]; ok {
					curWord := curValue[lastSpaceIdx+1:]
					prevSpaceIdx := strings.LastIndex(curValue[:lastSpaceIdx], string(SPACE))
					var prevWord string
					if prevSpaceIdx == -1 {
						prevWord = command
					} else {
						prevWord = curValue[prevSpaceIdx+1 : lastSpaceIdx]
					}
					cmd := exec.Command(script, command, curWord, prevWord)
					COMP_ENVs := []string{
						"COMP_LINE=" + curValue,
						"COMP_POINT=" + strconv.Itoa(len(curValue)),
					}
					cmd.Env = append(os.Environ(), COMP_ENVs...)
					result, err := cmd.Output()
					trimmed := strings.TrimRight(string(result), "\n")
					if err != nil || trimmed == "" {
						fmt.Print(ShellSpecialCode.BellChar)
						_printUserInput(strBuilder.String())
						continue
					}
					matches := strings.Split(trimmed, "\n")
					if len(matches) == 0 {
						fmt.Print(ShellSpecialCode.BellChar)
						_printUserInput(strBuilder.String())
						IsTabPressed = false
					} else if len(matches) == 1 {
						strBuilder.Reset()
						strBuilder.WriteString(curValue[:lastSpaceIdx+1] + trimmed + string(SPACE))
						_printUserInput(strBuilder.String())
						IsTabPressed = false
					} else if len(matches) > 1 {
						slices.SortFunc(matches, strings.Compare)
						// select common prefix
						cp := LCP(matches)
						if len(cp) > len(curWord) {
							strBuilder.WriteString(string(cp[len(curWord):]))
							_printUserInput(strBuilder.String())
							continue
						}
						if !IsTabPressed {
							fmt.Print(ShellSpecialCode.BellChar)
							_printUserInput(strBuilder.String())
							IsTabPressed = true
						} else {
							fmt.Print("\r\n" + strings.Join(matches, "  "))
							fmt.Print("\r\n")
							_printUserInput(strBuilder.String())
							IsTabPressed = false
						}
					}
					continue
				}
				// File path auto complete if the command is not in the Completer map
				fileMatches := make([]string, 0, 4)
				pathSegment := curValue[lastSpaceIdx+1:]
				var pathPrefix string
				lastSlashIdxFromPath := strings.LastIndex(pathSegment, string(os.PathSeparator))
				lookupPath := "."
				if lastSlashIdxFromPath != -1 {
					lookupPath = filepath.Join(lookupPath, pathSegment[:lastSlashIdxFromPath])
					pathPrefix = pathSegment[lastSlashIdxFromPath+1:]
				} else {
					pathPrefix = pathSegment
				}
				entries, _ := os.ReadDir(lookupPath)
				//fmt.Println("DEBUG: entries=", entries)
				for _, entry := range entries {
					if strings.HasPrefix(strings.ToLower(entry.Name()), strings.ToLower(pathPrefix)) {
						if entry.IsDir() {
							fileMatches = append(fileMatches, entry.Name()+string(os.PathSeparator))
						} else {
							fileMatches = append(fileMatches, entry.Name())
						}
					}
				}
				//fmt.Println("DEBUG: matches=", fileMatches)
				if len(fileMatches) == 0 {
					fmt.Print(ShellSpecialCode.BellChar)
					_printUserInput(strBuilder.String())
					IsTabPressed = false
				} else if len(fileMatches) == 1 {
					strBuilder.Reset()
					// from start to the last space + the path to the last slash + the matched file + space
					newString := curValue[:lastSpaceIdx+1] + pathSegment[:lastSlashIdxFromPath+1] + fileMatches[0]
					if !strings.HasSuffix(newString, string(os.PathSeparator)) {
						newString += string(SPACE)
					}
					strBuilder.WriteString(newString)
					_printUserInput(strBuilder.String())
					isCommandCompletion = false
				} else if len(fileMatches) > 1 {
					slices.SortFunc(fileMatches, strings.Compare)
					// select common prefix
					commonPrefix := LCP(fileMatches)
					if len(commonPrefix) > len(pathPrefix) {
						strBuilder.WriteString(string(commonPrefix[len(pathPrefix):]))
						_printUserInput(strBuilder.String())
						continue
					}
					if IsTabPressed {
						fmt.Print("\r\n" + strings.Join(fileMatches, "  "))
						fmt.Print("\r\n")
						_printUserInput(strBuilder.String())
						IsTabPressed = false
					} else {
						fmt.Print(ShellSpecialCode.BellChar)
						_printUserInput(strBuilder.String())
						IsTabPressed = true
					}
				}
				continue
			}
			// original stuff
			var matches = make([]string, 0, 8)
			for command, _ := range AutoCompleteCommandMap {
				if strings.HasPrefix(strings.ToLower(command), strings.ToLower(curValue)) {
					matches = append(matches, command)
				}
			}

			if len(matches) == 0 {
				fmt.Print(ShellSpecialCode.BellChar)
				IsTabPressed = false
				_printUserInput(strBuilder.String())
			}
			if len(matches) == 1 {
				strBuilder.Reset()
				strBuilder.WriteString(matches[0] + string(SPACE))
				IsTabPressed = false
				_printUserInput(strBuilder.String())
			}
			if len(matches) > 1 {
				slices.SortFunc(matches, strings.Compare)
				// select common prefix
				commonPrefix := LCP(matches)
				if len(commonPrefix) > len(curValue) {
					strBuilder.WriteString(string(commonPrefix[len(curValue):]))
					_printUserInput(strBuilder.String())
					continue
				}
				if IsTabPressed {
					slices.SortFunc(matches, strings.Compare)
					fmt.Print("\r\n" + strings.Join(matches, "  "))
					fmt.Print("\r\n")
					_printUserInput(strBuilder.String())
					IsTabPressed = false
				} else {
					fmt.Print(ShellSpecialCode.BellChar)
					//_printUserInput(ShellSpecialCode.BellChar)
					_printUserInput(strBuilder.String())
					IsTabPressed = true
				}

			}
		case KeyStroke.ENTER:
			// flush buffer and return
			fmt.Print("\r\n")
			return strBuilder.String(), nil
		case KeyStroke.BACKSPACE, KeyStroke.BACKSPACE_LEGACY:
			// remove last char in builder
			curStr := strBuilder.String()
			strBuilder.Reset()
			if len(curStr) != 0 {
				strBuilder.WriteString(curStr[:len(curStr)-1])
			}
			_printUserInput(strBuilder.String())
		case KeyStroke.CTRL_C:
			os.Exit(0)
		default:
			strBuilder.WriteByte(buffer[0])
			IsTabPressed = false
			_printUserInput(strBuilder.String())
		}
	}
}

func LCP(matches []string) []rune {
	commonPrefix := []rune(matches[0])
	for _, match := range matches[1:] {
		matchChars := []rune(match)
		for i := 0; i < len(commonPrefix); i++ {
			if len(matchChars) <= i || commonPrefix[i] != rune(match[i]) {
				commonPrefix = matchChars[:i]
			}
		}
	}
	return commonPrefix
}

func _printUserInput(contentOnly string) {
	fmt.Printf(ShellSpecialCode.CarriageReturn+"$ %s"+ShellSpecialCode.EraseToEndOfLine, contentOnly)
}

func ResetStd() {
	if os.Stdout != stdout {
		_ = os.Stdout.Close()
		os.Stdout = stdout
	}
	if os.Stderr != stderr {
		_ = os.Stderr.Close()
		os.Stderr = stderr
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
//
//	func checkCommandExist(command string) (string, error) {
//		paths := getSplitPath()
//		for _, path := range paths {
//			exist, absPath := isCommandPathExe(path, command)
//			if exist {
//				return absPath, nil
//			}
//		}
//		return "", errors.New("command not exist on path")
//	}
//
//func _isCommandPathExe(path string, command string) (bool, string) {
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

func getCommandPathMap(paths []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, path := range paths {
		entries, err := os.ReadDir(path)
		if err != nil {
			// outdated path, unauthorized path, skip
			continue
		}
		for _, entry := range entries {
			if _isExecutable(entry) {
				result[entry.Name()] = path
			}
		}
	}
	return result, nil
}

func getSplitPath() []string {
	return slices.DeleteFunc(strings.Split(os.Getenv(PATH), string(PathSplitter)), removeEmptyEntry)
}

func removeEmptyEntry(s string) bool {
	return s == ""
}
func _isExecutable(entry os.DirEntry) bool {
	if !entry.IsDir() {
		if runtime.GOOS == "windows" {
			ext := filepath.Ext(entry.Name()) // includes the dot: ".exe"
			return slices.Contains(WindowsExecExts, strings.ToLower(ext))
		}
		// this for submission
		fileInfo, _ := entry.Info()
		isAllowExecute := fileInfo.Mode().Perm()&0111 != 0
		return isAllowExecute
	}
	return false
}
func _isFlagArgument(arg string) bool {
	return strings.HasPrefix(arg, "-")
}

type Job struct {
	ID       int
	Command  string
	Pid      int
	Status   JobStatus
	InitDate time.Time
}

type JobStatus string

const (
	Running JobStatus = "Running"
	Stopped JobStatus = "Stopped"
	Done    JobStatus = "Done"
	Error   JobStatus = "Error"
)
