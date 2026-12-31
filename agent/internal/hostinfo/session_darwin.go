//go:build darwin

package hostinfo

import (
	"context"
	"os/exec"
	"time"
)

func output(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

func readLoggedInUser() *string {
	out, err := output("/usr/bin/stat", "-f", "%Su", "/dev/console")
	if err != nil {
		return nil
	}
	return consoleUser(out)
}

func readHardware() Hardware {
	out, err := output("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
	if err != nil {
		return Hardware{}
	}
	return parseIOReg(out)
}

func readBootTime() *time.Time {
	out, err := output("/usr/sbin/sysctl", "-n", "kern.boottime")
	if err != nil {
		return nil
	}
	return parseBootTime(out)
}
