//go:build !windows

package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func showPrompt(context.Context, protocol.Prompt) (int, error) {
	return 0, errors.New("bildirim desteklenmiyor")
}

// Bu platformda yeniden başlatma desteklenmez; açılış zamanı bilinmiyor sayılır.
func bootTime() (t time.Time) { return }

func requestRestart(context.Context, int) error {
	return errors.New("yeniden başlatma desteklenmiyor")
}
