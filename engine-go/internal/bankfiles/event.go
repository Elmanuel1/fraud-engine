package bankfiles

import (
	"context"
	"fmt"
	"time"

	"fraudengine/internal/model"
)

// Event is something a customer did, or that happened to their account.
type Event struct {
	At      time.Time
	Account string
	Kind    string
	Device  string
	Payee   string // the account that a new beneficiary has
}

// Customers saves what happened to a customer.
type Customers interface {
	Happened(ctx context.Context, account string, event model.Event) error
	UsedPhone(ctx context.Context, account, device string, at time.Time) error
}

// Save tells what happened, and on which phone. A password can be reset from anybody's phone.
func (e Event) Save(ctx context.Context, to Customers) error {
	happened, err := e.happened()
	if err != nil {
		return err
	}
	if happened != nil {
		err = to.Happened(ctx, e.Account, happened)
	}
	if err != nil || e.Device == "" || e.Kind == "PASSWORD_RESET" {
		return err
	}
	return to.UsedPhone(ctx, e.Account, e.Device, e.At)
}

// happened is nil for a login, which is only a use of a phone.
func (e Event) happened() (model.Event, error) {
	switch e.Kind {
	case "PASSWORD_RESET":
		return model.PasswordReset{At: e.At, Device: e.Device}, nil
	case "DEVICE_REGISTERED":
		return model.PhoneAdded{At: e.At, Device: e.Device}, nil
	case "SIM_SWAPPED":
		return model.SIMSwapped{At: e.At}, nil
	case "LIMIT_RAISED":
		return model.LimitRaised{At: e.At}, nil
	case "BENEFICIARY_ADDED":
		return model.BeneficiaryAdded{At: e.At, Account: e.Payee}, nil
	case "LOGIN":
		return nil, nil
	}
	return nil, fmt.Errorf("unknown event %q", e.Kind)
}
