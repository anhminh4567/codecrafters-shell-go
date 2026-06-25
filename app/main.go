package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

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
const PipeCommand = '|'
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
var HistoryCommand = "history"
var DeclareCommand = "declare"
var BuiltInCommands = []string{ExitCommand, EchoCommand, TypeCommand, PwdCommand, CdCommand, CompleteCommand, JobsCommand, HistoryCommand, DeclareCommand}
var BuiltInAutoCompleteCommandMap = map[string]string{
	"echo":     EchoCommand + string(SPACE),
	"exit":     ExitCommand + string(SPACE),
	"pwd":      PwdCommand + string(SPACE),
	"cd":       CdCommand + string(SPACE),
	"type":     TypeCommand + string(SPACE),
	"complete": CompleteCommand + string(SPACE),
	"jobs":     JobsCommand + string(SPACE),
	"history":  HistoryCommand + string(SPACE),
	"declare":  DeclareCommand + string(SPACE),
}
var AutoCompleteCommandMap = make(map[string]string)
var CompletionRegistry = make(map[string]string) // command -> script path
var stdout = os.Stdout
var stderr = os.Stderr
var IsTabPressed = false
var GlobalJobs = make(map[string]*Job)
var History = &HistoryStore{
	Commands: make([]string, 0, 16),
	Current:  0,
}
var VariableStore = &DeclareStore{
	Variables: make(map[string]string),
}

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
	pathHisFile := os.Getenv("HISTFILE")
	if pathHisFile != "" && _isAFile(pathHisFile) == nil {
		content, err := os.ReadFile(pathHisFile)
		if err == nil {
			History.LoadFromBytes(content)
		}
	}
}

func main() {
	//isNotBreak := true
	defer ResetStd()
	for {
		ResetStd()
		Run()
		CheckBackgroundJobs()
	}

}

func Exit(code int) {
	if histFile := os.Getenv("HISTFILE"); histFile != "" {
		_ = History.AppendToFile(histFile)
	}
	os.Exit(code)
}

func CheckBackgroundJobs() {
	_ = _printAndDeleteDoneJob(true, os.Stdout)
}

func expandVariables(tokens []string) []string {
	expanded := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if strings.Contains(token, "$") {
			expandedToken := expandToken(token)
			if expandedToken != "" {
				expanded = append(expanded, expandedToken)
			}
		} else {
			expanded = append(expanded, token)
		}
	}
	return expanded
}

func expandToken(token string) string {
	result := strings.Builder{}
	i := 0
	for i < len(token) {
		if token[i] == '$' {
			if i+1 < len(token) && token[i+1] == '{' { // ${VAR} format
				endIdx := strings.Index(token[i:], "}")
				if endIdx != -1 {
					varName := token[i+2 : i+endIdx]
					if value, ok := VariableStore.Get(varName); ok {
						result.WriteString(value)
					}
					i += endIdx + 1
					continue
				}
			} else if i+1 < len(token) { // $VAR format
				start := i + 1
				end := start
				for end < len(token) && (unicode.IsLetter(rune(token[end])) || unicode.IsDigit(rune(token[end])) || token[end] == '_') {
					end++
				}
				if end > start {
					varName := token[start:end]
					if value, ok := VariableStore.Get(varName); ok {
						result.WriteString(value)
					}
					i = end
					continue
				}
			}
		}
		result.WriteByte(token[i])
		i++
	}
	return result.String()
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
	// expand variables
	tokens = expandVariables(tokens)
	// setup pipes
	pipes := make([][]string, 0)
	if slices.Contains(tokens, string(PipeCommand)) {
		pipeIndices := make([]int, 0)
		// get pipe index
		for i, token := range tokens {
			if token == string(PipeCommand) {
				pipeIndices = append(pipeIndices, i)
			}
		}
		start := 0
		for _, idx := range pipeIndices {
			pipes = append(pipes, tokens[start:idx])
			start = idx + 1
		}
		pipes = append(pipes, tokens[start:])
	} else {
		// no pipe — treat the whole input as one segment
		pipes = append(pipes, tokens)
	}
	// add to history
	History.AddCommand(input)
	var stages []*PipeStage
	for _, pipeTokens := range pipes {
		command := pipeTokens[0]
		var args []string
		var stdRedirectIdx = -1
		if len(pipeTokens) > 1 {
			args = pipeTokens[1:]
			for i, arg := range args {
				if slices.Contains(StdOps, arg) {
					stdRedirectIdx = i
					break
				}
			}
		}
		var stdoutOverride io.Writer // interface default to nil
		var stderrOverride io.Writer
		if stdRedirectIdx != -1 {
			var fileName = args[stdRedirectIdx+1]
			var stdOp = args[stdRedirectIdx]
			args = args[0:stdRedirectIdx]
			var file *os.File
			if slices.Contains(StdOutRedirects, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(0666))
				stdoutOverride = file
			} else if slices.Contains(StdErrRedirects, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(0666))
				stderrOverride = file
			} else if slices.Contains(StdOutAppend, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.FileMode(0666))
				stdoutOverride = file
			} else if slices.Contains(StdErrAppend, stdOp) {
				file, err = os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.FileMode(0666))
				stderrOverride = file
			}
			if err != nil {
				panic(err)
			}
		}
		var stage = &PipeStage{
			Cmd:            exec.Command(command, args...),
			Args:           args,
			Command:        command,
			StdoutOverride: stdoutOverride,
			StderrOverride: stderrOverride,
		}
		stages = append(stages, stage)
	}
	if len(stages) == 0 {
		return
	} else if len(stages) == 1 {
		// ordinary case
		stage := stages[0]
		command := stage.Command
		args := stage.Args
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
				jobID := nextJobID()
				job := Job{
					ID:       jobID,
					Command:  strings.Join(append([]string{command}, args...), " ") + " &",
					Pid:      cmd.Process.Pid,
					Status:   Running,
					InitDate: time.Now(),
				}
				jobId := strconv.Itoa(jobID)
				GlobalJobs[jobId] = &job
				fmt.Printf("[%d] %d\n", jobID, cmd.Process.Pid)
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
			outW := io.Writer(os.Stdout)
			errW := io.Writer(os.Stderr)
			if stage.StdoutOverride != nil {
				outW = stage.StdoutOverride
			}
			if stage.StderrOverride != nil {
				errW = stage.StderrOverride
			}
			err = executeCommand(command, args, os.Stdin, outW, errW)
		}
	} else {
		// pipe case
		err = runPipeline(stages, false, os.Stdin, os.Stdout, os.Stderr)
	}

}

func runPipeline(stages []*PipeStage, background bool, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	// setup pipes between stages
	lastidx := len(stages) - 1
	for i := 0; i < lastidx; i++ {
		curStage := stages[i]
		nextStage := stages[i+1]
		// init a pipe writer in mem (built in) (but should learn more about os.Pipe() and io.Pipe() and how to use them)
		// learn whether a pipe hear is just a file read and writer and may "all road lead to a file"
		r, w, err := os.Pipe()
		if err != nil {
			return err
		}
		curStage.Cmd.Stdout = w
		nextStage.Cmd.Stdin = r
		if i == 0 {
			curStage.Cmd.Stdin = stdin
			if curStage.StdinOverride != nil {
				curStage.Cmd.Stdin = curStage.StdinOverride // explicit < file
			}
		}
		// check override stdin (expected)

		if curStage.StdoutOverride != nil {
			curStage.Cmd.Stdout = curStage.StdoutOverride // explicit > file
			r.Close()
			w.Close()
		} else {
			if nextStage.StdinOverride != nil {
				nextStage.Cmd.Stdin = nextStage.StdinOverride
				r.Close()
			}
		}
	}

	// builtin wait, goroutine
	var wg sync.WaitGroup
	stages[lastidx].Cmd.Stdout = stdout
	stages[lastidx].Cmd.Stderr = stderr
	for _, stage := range stages {
		if _isBuiltin(stage.Command) {
			wg.Add(1)
			go func(s *PipeStage) {
				defer wg.Done()
				defer func() {
					// only close pipe write ends — never close os.Stdout (last stage writes to terminal)
					if f, ok := s.Cmd.Stdout.(*os.File); ok && f != os.Stdout {
						f.Close()
					}
				}()
				executeCommand(s.Command, s.Args, s.Cmd.Stdin, s.Cmd.Stdout, s.Cmd.Stderr)
			}(stage)
		} else {
			if err := stage.Cmd.Start(); err != nil {
				return err
			}
		}

	}
	// close write ends of external command pipes (builtins close their own in the goroutine)
	for i := 0; i < lastidx; i++ {
		if !_isBuiltin(stages[i].Command) {
			if w, ok := stages[i].Cmd.Stdout.(*os.File); ok {
				w.Close()
			}
		}
	}

	// wait for builtin goroutines first, then external processes
	wg.Wait()
	for _, stage := range stages {
		if !_isBuiltin(stage.Command) {
			stage.Cmd.Wait()
		}
	}

	return nil
}

func nextJobID() int {
	jobID := 1
	for {
		if _, exists := GlobalJobs[strconv.Itoa(jobID)]; !exists {
			return jobID
		}
		jobID++
	}
}

func executeCommand(command string, args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	var err error
	if strings.EqualFold(command, ExitCommand) {
		Exit(0)
	}
	// echo command
	if strings.HasPrefix(command, EchoCommand) {
		fmt.Fprintln(stdout, strings.Join(args, " "))
		return nil
	}
	// pwd command
	if strings.HasPrefix(command, PwdCommand) {
		wd, _ := os.Getwd()
		fmt.Fprintln(stdout, wd)
		return nil
	}
	// cd command
	if strings.HasPrefix(command, CdCommand) {
		if args[0] == "~" {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintln(stderr, "Error getting user home directory. Do nothing")
			} else {
				_ = os.Chdir(home)
				return nil
			}
		}
		err = os.Chdir(args[0])
		if err != nil {
			fmt.Fprintln(stderr, command+": "+args[0]+MessageNoSuchDirectory)
		}
		return nil
	}
	// complete command
	if strings.HasPrefix(command, CompleteCommand) {
		for i, arg := range args {
			if arg == "-r" {
				if i+1 < len(args) {
					delete(CompletionRegistry, args[i+1])
				}
				return nil
			}
			if arg == "-C" {
				if i+2 < len(args) {
					CompletionRegistry[args[i+2]] = args[i+1]
				}
				return nil
			}
			if arg == "-p" {
				if i+1 < len(args) {
					cmdName := args[i+1]
					if script, ok := CompletionRegistry[cmdName]; ok {
						fmt.Fprintf(stdout, "complete -C '%s' %s\n", script, cmdName)
					} else {
						fmt.Fprintf(stderr, "complete: %s: no completion specification\n", cmdName)
					}
				}
				return nil
			}
		}
	}
	// jobs command
	if strings.HasPrefix(command, JobsCommand) {
		return _printAndDeleteDoneJob(false, stdout)
	}

	// history command
	if strings.HasPrefix(command, HistoryCommand) {
		var limit = -1
		rVal := ""
		wVal := ""
		aVal := ""
		if len(args) > 0 {
			for i := 0; i < len(args); i++ {
				arg := args[i]
				if arg == "-r" {
					if i+1 < len(args) {
						rVal = args[i+1]
						i += 1
					}
					continue
				}
				if arg == "-w" {
					if i+1 < len(args) {
						wVal = args[i+1]
						i += 1
					}
					continue
				}
				if arg == "-a" {
					if i+1 < len(args) {
						aVal = args[i+1]
						i += 1
					}
					continue
				}
				limit, err = strconv.Atoi(arg)
				if err != nil {
					return err
				}
			}

		}
		if rVal != "" {
			err := _isAFile(rVal)
			if err != nil {
				return err
			}
			// add file content to history
			content, err := os.ReadFile(rVal)
			if err != nil {
				return err
			}
			History.LoadFromBytes(content)
			return nil
		} else if wVal != "" {
			return History.WriteToFile(wVal)
		} else if aVal != "" {
			return History.AppendToFile(aVal)
		}
		History.PrintHistory(stdout, limit)
		return nil
	}
	// declare command
	if strings.HasPrefix(command, DeclareCommand) {
		pVal := ""
		declareVarToken := ""
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if strings.Contains(arg, "=") {
				declareVarToken = arg
				break
			}
			if arg == "-p" {
				if i+1 < len(args) {
					pVal = args[i+1]
					i += 1
				}
				break
			}
		}
		if pVal != "" {
			if varVal, ok := VariableStore.Get(pVal); ok {
				//declare -- foo="bar"
				fmt.Fprintln(stdout, "declare -- "+pVal+"="+"\""+varVal+"\"")
			} else {
				fmt.Fprintln(stdout, "declare: "+pVal+": not found")
			}
		} else if declareVarToken != "" {
			varParts := strings.SplitN(declareVarToken, "=", 2)
			if !VariableStore.Validate(varParts[0]) {
				fmt.Fprintln(stderr, "declare: `"+declareVarToken+"': not a valid identifier")
			}
			VariableStore.Set(varParts[0], varParts[1])
		}
		return nil
	}
	// type command
	if strings.HasPrefix(command, TypeCommand) {
		tobeCheckCommand := args[0]
		if slices.Contains(BuiltInCommands, tobeCheckCommand) {
			fmt.Fprintln(stdout, tobeCheckCommand+MessageIsBuiltInShellType)
		} else if path, err := exec.LookPath(tobeCheckCommand); err != nil {
			fmt.Fprintln(stdout, tobeCheckCommand+MessageNotIsBuiltInShellType)
		} else {
			fmt.Fprintln(stdout, tobeCheckCommand+" is "+path)
		}
		return nil
	}
	// external command
	if _, err := exec.LookPath(command); err == nil {
		cmd := exec.Command(command, args...)
		cmd.Stdin = stdin
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		_ = cmd.Run()
		return nil
	}
	fmt.Fprintln(stdout, command+MessageCommandNotFound)
	return nil
	// this should be resolved using defer () by refactor all these shit into a method in for loop
	// at least split the parse token and eval command
}

func _isAFile(path string) error {
	fileInfo, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fileInfo.IsDir() {
		return errors.New(path + ": is a directory")
	}
	return nil
}

func _printAndDeleteDoneJob(onlyDisplayDoneJobs bool, out io.Writer) error {
	var firstMostRecentJob *Job
	var secondMostRecentJob *Job
	jobArray := slices.Collect(maps.Values(GlobalJobs))
	if len(jobArray) == 0 {
		return nil
	}
	firstMostRecentJob = slices.MaxFunc(jobArray, func(a, b *Job) int {
		return a.InitDate.Compare(b.InitDate)
	})
	if firstMostRecentJob != nil {
		remainingJobs := slices.DeleteFunc(jobArray, func(job *Job) bool {
			return job.ID == firstMostRecentJob.ID
		})
		if len(remainingJobs) > 0 {
			secondMostRecentJob = slices.MaxFunc(remainingJobs, func(a, b *Job) int {
				return a.InitDate.Compare(b.InitDate)
			})
		}
	}

	// sort jobArray by Job ID to display in order [1], [2], [3]
	sortedJobs := slices.SortedFunc(maps.Values(GlobalJobs), func(a, b *Job) int {
		return a.ID - b.ID
	})

	for _, job := range sortedJobs {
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
			fmt.Fprintf(out, "[%s]+  %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
		} else if secondMostRecentJob != nil && job.ID == secondMostRecentJob.ID {
			fmt.Fprintf(out, "[%s]-  %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
		} else {
			fmt.Fprintf(out, "[%s]   %s                 %s\n", strconv.Itoa(job.ID), job.Status, displayCmd)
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
	// buffer size =3 to handle arrow keys (escape sequences)
	buffer := make([]byte, 3)
	strBuilder := strings.Builder{}
	for {
		n, err := os.Stdin.Read(buffer)
		if err != nil {
			panic("error reading stdin")
		}
		//fmt.Fprintf(os.Stderr, "\r\n[DEBUG] n=%d, bytes=%v\r\n", n, buffer[:n])

		// Check for arrow keys (they check their own length)
		if KeyStroke.IsUpArrow(buffer[:n]) {
			command, ok := History.MoveUp()
			if ok {
				strBuilder.Reset()
				strBuilder.WriteString(command)
			}
			_printUserInput(strBuilder.String())
			continue
		} else if KeyStroke.IsDownArrow(buffer[:n]) {
			command, ok := History.MoveDown()
			if ok {
				strBuilder.Reset()
				strBuilder.WriteString(command)
			}
			_printUserInput(strBuilder.String())
			continue
		}

		// Process each byte read
		for i := 0; i < n; i++ {
			stroke := int(buffer[i])

			if KeyStroke.TAB == stroke {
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
			} else if KeyStroke.ENTER == stroke {
				// flush buffer and return
				fmt.Print("\r\n")
				return strBuilder.String(), nil
			} else if KeyStroke.BACKSPACE == stroke || KeyStroke.BACKSPACE_LEGACY == stroke {
				// remove last char in builder
				curStr := strBuilder.String()
				strBuilder.Reset()
				if len(curStr) != 0 {
					strBuilder.WriteString(curStr[:len(curStr)-1])
				}
				_printUserInput(strBuilder.String())
			} else if KeyStroke.CTRL_C == stroke {
				Exit(0)
			} else {
				strBuilder.WriteByte(buffer[i])
				IsTabPressed = false
				_printUserInput(strBuilder.String())
			}
		} // end for loop over bytes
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
func _isBuiltin(command string) bool {
	return slices.Contains(BuiltInCommands, command)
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

type PipeStage struct {
	Cmd            *exec.Cmd
	Args           []string
	Command        string
	StdinOverride  io.ReadCloser
	StdoutOverride io.Writer
	StderrOverride io.Writer
}

type HistoryStore struct {
	Commands     []string
	Current      int
	LastAppended int // Tracks the index of the last command appended to a file
}

func (h *HistoryStore) AddCommand(command string) {
	h.Commands = append(h.Commands, command)
	h.Current = len(h.Commands) // Point beyond the last command (for next UP press)
}

func (h *HistoryStore) LoadFromBytes(content []byte) {
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	for _, line := range lines {
		if line != "" {
			h.AddCommand(line)
		}
	}
	h.LastAppended = len(h.Commands)
}

func (h *HistoryStore) WriteToFile(filePath string) error {
	historyToLines := strings.Join(h.Commands, "\n") + "\n"
	return os.WriteFile(filePath, []byte(historyToLines), os.FileMode(0666))
}

func (h *HistoryStore) AppendToFile(filePath string) error {
	if fileInfo, err := os.Stat(filePath); err != nil {
		return h.WriteToFile(filePath)
	} else if fileInfo.IsDir() {
		return errors.New(filePath + ": is a directory")
	}

	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	newCommands := h.Commands[h.LastAppended:]
	if len(newCommands) > 0 {
		historyToLines := strings.Join(newCommands, "\n") + "\n"
		_, err = file.WriteString(historyToLines)
		if err != nil {
			return err
		}
		h.LastAppended += len(newCommands)
	}
	return nil
}
func (h *HistoryStore) PrintHistory(out io.Writer, limit int) {
	start := 0
	if limit != -1 {
		if len(h.Commands) > limit {
			start = len(h.Commands) - limit
		}
	}
	for i := start; i < len(h.Commands); i++ {
		fmt.Fprintf(out, "    %d  %s\n", i+1, h.Commands[i])
	}
}
func (h *HistoryStore) MoveUp() (string, bool) {
	if len(h.Commands) == 0 {
		return "", false
	}
	if h.Current >= len(h.Commands) {
		h.Current = len(h.Commands) - 1
	} else if h.Current > 0 {
		h.Current--
	}
	return h.Commands[h.Current], true
}
func (h *HistoryStore) MoveDown() (string, bool) {
	if len(h.Commands) == 0 {
		return "", false
	}
	if h.Current < len(h.Commands)-1 {
		h.Current++
		return h.Commands[h.Current], true
	}
	// return empty string to clear the prompt
	return "", true
	//return h.Commands[h.Current], true
}

type DeclareStore struct {
	Variables map[string]string
}

func (d *DeclareStore) Set(key, value string) {
	if d.Variables == nil {
		d.Variables = make(map[string]string)
	}
	d.Variables[key] = value
}
func (d *DeclareStore) Get(key string) (string, bool) {
	value, exists := d.Variables[key]
	return value, exists
}
func (d *DeclareStore) Delete(key string) {
	delete(d.Variables, key)
}

var InvalidChars = []rune{' ', '\t', '\n', '!', '@', '#', '$', '%', '^', '&', '*', '(', ')', '-', '+', '=', '{', '}', '[', ']', '|', '\\', ':', ';', '"', '\'', '<', '>', ',', '.', '?', '/', '`'}

func (d *DeclareStore) Validate(key string) bool {
	if len(key) == 0 {
		return false
	}
	firstChar := rune(key[0])
	if unicode.IsDigit(firstChar) {
		return false
	}
	for _, char := range key {
		if slices.Contains(InvalidChars, char) {
			return false
		}
	}
	return true
}
