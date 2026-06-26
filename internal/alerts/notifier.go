package alerts

import "github.com/Masrkai/areyousad/pkg/models"

// Notifier defines the contract for dispatching alert notifications.
type Notifier interface {
	Notify(message models.AlertMessage) error
}
