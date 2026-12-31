package main

import (
	"os"
	"os/exec"
	"runtime"
)

// notify shows a desktop notification. Without one the result is still in the records.
var notify = func(title, text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("osascript", "-e", `on run argv
display notification (item 2 of argv) with title (item 1 of argv)
end run`, title, text)
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-Command", `Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$n = New-Object System.Windows.Forms.NotifyIcon
$n.Icon = [System.Drawing.SystemIcons]::Information
$n.Visible = $true
$n.ShowBalloonTip(10000, $env:STACKRUDDER_TITLE, "$env:STACKRUDDER_TEXT ", 'Info')
Start-Sleep 10
$n.Dispose()`)
		cmd.Env = append(os.Environ(), "STACKRUDDER_TITLE="+title, "STACKRUDDER_TEXT="+text)
	default:
		cmd = exec.Command("notify-send", "--", title, text)
	}
	_ = cmd.Run()
}
