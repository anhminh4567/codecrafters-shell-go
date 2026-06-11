package KeyStroke

import "runtime"

// ASCII values
var TAB = 9
var ENTER = func() int {
	os := runtime.GOOS
	switch os {
	case "windows":
		return 13

	case "linux":
		return 10
	default:
		return 10
	}
}()
var CTRL_C = 3
var BACKSPACE_LEGACY = 8
var BACKSPACE = 127
