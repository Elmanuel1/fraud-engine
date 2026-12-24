package main

import (
	"time"

	"fraudengine/internal/model"
)

// record is one line from Python: a case, and what the rules of its group said.
type record struct {
	Group   string  `json:"group"`
	Answers [][]any `json:"answers"`
	Case    struct {
		Payment  paid     `json:"p"`
		Sender   sender   `json:"s"`
		Receiver receiver `json:"r"`
		Links    struct {
			Reports     int      `json:"reports"`
			Watchlisted bool     `json:"watchlisted"`
			Fast        bool     `json:"fast"`
			Phone       int      `json:"phone_with_reported"`
			Owner       int      `json:"owner_with_reported"`
			From        int      `json:"money_from_reported"`
			Destination int      `json:"destination_with_reported"`
			Members     []string `json:"members"`
			Kinds       []string `json:"kinds"`
		} `json:"links"`
		Users  []string `json:"users"`
		Signs  []string `json:"signs"`
		From   *int64   `json:"from"`
		Points int      `json:"points"`
		Shares bool     `json:"shares"`
		Held   int      `json:"held"`
		Start  *int64   `json:"start"`
	} `json:"case"`
}

type paid struct {
	At              *int64
	Dest, Device    string
	Amount, Balance int64
}

func (p paid) payment() model.Payment {
	return model.Payment{At: when(p.At), Dest: p.Dest, Device: p.Device, Amount: p.Amount, Balance: p.Balance}
}

type sender struct {
	Phone, Ben, Pw, Sim, Lim *int64
	Loan                     []int64
	N, T                     int64
}

func (s sender) customer(p paid) model.Customer {
	known := model.Customer{Totals: model.Totals{Payments: s.N, Total: s.T}}
	add := func(at *int64, event model.Event) {
		if at != nil {
			known.History.Add(event)
		}
	}
	add(s.Phone, model.PhoneAdded{At: when(s.Phone), Device: p.Device})
	add(s.Ben, model.BeneficiaryAdded{At: when(s.Ben), Account: p.Dest})
	add(s.Pw, model.PasswordReset{At: when(s.Pw)})
	add(s.Sim, model.SIMSwapped{At: when(s.Sim)})
	add(s.Lim, model.LimitRaised{At: when(s.Lim)})
	if len(s.Loan) == 2 {
		add(&s.Loan[0], model.LoanTaken{At: when(&s.Loan[0]), Amount: s.Loan[1]})
	}
	return known
}

type receiver struct {
	Opened, Born, Last *int64
	Segment            string
}

func (r receiver) customer() model.Customer {
	return model.Customer{
		Profile: model.Profile{OpenedAt: when(r.Opened), Segment: r.Segment, Born: when(r.Born)},
		Totals:  model.Totals{LastPayment: when(r.Last)},
	}
}

func when(microseconds *int64) time.Time {
	if microseconds == nil {
		return time.Time{}
	}
	return time.UnixMicro(*microseconds).UTC()
}
