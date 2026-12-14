package notify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// TimerExpired emits a terminal bell and/or desktop notification via notify-send.
// Both are best-effort and non-blocking.
func TimerExpired(terminalBell bool, desktopNotify bool) {
	if terminalBell {
		_, _ = fmt.Fprint(os.Stdout, "\a")
	}
	if desktopNotify {
		go sendDesktopNotification(
			"Bounty Board — Time's Up!",
			"Your banked reward timer hit 00:00. Complete another bounty to earn more playtime!",
		)
	}
}

func sendDesktopNotification(title, body string) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-u", "normal", "-a", "Bounty Board", title, body)
	_ = cmd.Run()
}
