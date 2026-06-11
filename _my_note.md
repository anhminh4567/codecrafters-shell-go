## Challenge: Builtin Completion
link: https://app.codecrafters.io/courses/shell/stages/qp2?repo=e4e2fdaf-65b8-4d15-a0b6-d135f0806258
- \033[K (ANSI escape) is the standard, widely used method. It's what basically every real terminal app uses — bash, zsh, fish, vim, htop all use ANSI escapes for terminal manipulation.
- The more complete standard is the ANSI/VT100 escape codes:
- \033[K   — erase to end of line       (most common for your case)
- \033[2K  — erase entire line
- \033[A   — move cursor up 1 line
- \033[nC  — move cursor right n chars
- \r       — carriage return (move to col 0)
* the "proper" Go way, the same golang.org/x/term package you're already using has a bigger sibling — golang.org/x/term + golang.org/x/sys — but for shell-level work most people just use ANSI escapes directly, or a thin wrapper library like:
  * github.com/charmbracelet/bubbletea — full TUI framework, uses ANSI under the hood
  * github.com/peterh/liner — minimal readline-like, closest to what you're building 

asdf