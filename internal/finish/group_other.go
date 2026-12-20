//go:build !unix

package finish

import "os/exec"

func ownGroup(*exec.Cmd) {}
