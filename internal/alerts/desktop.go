package alerts

import (
	"fmt"
	"os/exec"

	"github.com/Masrkai/areyousad/pkg/models"
)

type DesktopNotifier struct{}

func NewDesktopNotifier() *DesktopNotifier {
	return &DesktopNotifier{}
}

func checkNotifySend() error {
	_, err := exec.LookPath("notify-send")
	return err
}

func (d *DesktopNotifier) Notify(message models.AlertMessage) error {
	if err := checkNotifySend(); err != nil {
		return fmt.Errorf("notify-send not available: %w", err)
	}

	urgency := "normal"
	icon := "network-idle"
	if message.State == models.StateDOWN {
		urgency = "critical"
		icon = "network-error"
	}

	cmd := exec.Command("notify-send",
		"-u", urgency,
		"-i", icon,
		"Down Detector",
		fmt.Sprintf("%s is %s", message.Target, message.State),
	)
	return cmd.Run()
}
