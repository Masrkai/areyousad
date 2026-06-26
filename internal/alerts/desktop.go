package alerts

import (
	"fmt"
	"os/exec"

	"github.com/Masrkai/areyousad/pkg/models"
)

// DesktopNotifier sends alerts via the OS notify-send command.
type DesktopNotifier struct{}

// NewDesktopNotifier creates a new desktop notification sender.
func NewDesktopNotifier() *DesktopNotifier {
	return &DesktopNotifier{}
}

// Notify dispatches a desktop notification using notify-send.
func (d *DesktopNotifier) Notify(message models.AlertMessage) error {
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
