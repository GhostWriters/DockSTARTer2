package exec

import "os/exec"

// detach does nothing: there's no sudo here that would ask in the terminal.
func detach(*exec.Cmd) {}
