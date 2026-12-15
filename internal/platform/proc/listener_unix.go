//go:build unix

package proc

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ssPID = regexp.MustCompile(`pid=(\d+)`)

func listenerPID(port int) (int, error) {
	if port <= 0 || port > 65535 {
		return 0, errors.New("proc: not a port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-t").Output(); err == nil {
		if first := strings.Fields(string(out)); len(first) > 0 {
			if pid, err := strconv.Atoi(first[0]); err == nil && pid > 0 {
				return pid, nil
			}
		}
	}
	if out, err := exec.CommandContext(ctx, "ss", "-H", "-ltnp", fmt.Sprintf("sport = :%d", port)).Output(); err == nil {
		if m := ssPID.FindStringSubmatch(string(out)); m != nil {
			if pid, err := strconv.Atoi(m[1]); err == nil && pid > 0 {
				return pid, nil
			}
		}
	}
	return 0, fmt.Errorf("proc: could not tell which process listens on port %d", port)
}
