//go:build !windows

package jobs

import (
	"context"
	"errors"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func showPrompt(context.Context, protocol.Prompt) (int, error) {
	return 0, errors.New("bildirim desteklenmiyor")
}
func requestRestart(context.Context, bool) error {
	return errors.New("yeniden başlatma desteklenmiyor")
}
