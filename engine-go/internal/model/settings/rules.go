package settings

// Rules has one section for each rule. defaults.toml explains each value.
type Rules struct {
	// Customer
	SIMSwap         Timed           `json:"sim_swap"`
	PasswordReset   Timed           `json:"password_reset"`
	LimitRaised     Timed           `json:"limit_raised"`
	ChildOwner      Switch          `json:"child_owner"`
	ManyAccounts    ManyAccounts    `json:"many_accounts"`
	OutgrownStudent OutgrownStudent `json:"outgrown_student"`

	// Payment
	NewBeneficiary Timed          `json:"new_beneficiary"`
	ShareOfBalance ShareOfBalance `json:"share_of_balance"`
	UnusualAmount  UnusualAmount  `json:"unusual_amount"`
	LoanSentOut    LoanSentOut    `json:"loan_sent_out"`
	RiskyPayer     RiskyPayer     `json:"risky_payer"`

	// Phone
	NewPhone         Timed            `json:"new_phone"`
	NewPhoneAfterCap NewPhoneAfterCap `json:"new_phone_after_cap"`
	ReportedPhone    Scored           `json:"reported_phone"`

	// Account
	Reported                Reported               `json:"reported"`
	Watchlist               Scored                 `json:"watchlist"`
	PhoneWithReported       Scored                 `json:"phone_with_reported"`
	OwnerWithReported       Scored                 `json:"owner_with_reported"`
	MoneyFromReported       Scored                 `json:"money_from_reported"`
	DestinationWithReported Scored                 `json:"destination_with_reported"`
	MovesMoneyFast          Scored                 `json:"moves_money_fast"`
	Ring                    Ring                   `json:"ring"`
	WatchedSender           WatchedSender          `json:"watched_sender"`
	NewAccountSharesPhone   NewAccountSharesPhone  `json:"new_account_shares_phone"`
	NewAccountLargePayment  NewAccountLargePayment `json:"new_account_large_payment"`
	Dormant                 Dormant                `json:"dormant"`
}

type Switch struct {
	Enabled bool `json:"enabled"`
}

func (s Switch) IsOn() bool { return s.Enabled }

type Scored struct {
	Switch
	Points int `json:"points"`
}

type Timed struct {
	Scored
	WithinHours int `json:"within_hours"`
}

type ManyAccounts struct {
	Switch
	FromAccounts int `json:"from_accounts"`
}

type OutgrownStudent struct {
	Switch
	FinishedByYears int `json:"finished_by_years"`
	AccountYears    int `json:"account_years"`
}

type Reported struct {
	Scored
	RepeatPoints int `json:"repeat_points"`
	RepeatFrom   int `json:"repeat_from"`
}

type Ring struct {
	Switch
	LeastMembers     int `json:"least_members"`
	LeastKindsOfLink int `json:"least_kinds_of_link"`
}

type WatchedSender struct {
	Timed
	Signs []string `json:"signs"`
}

type NewAccountSharesPhone struct {
	Switch
	NewerThanDays int `json:"newer_than_days"`
}

type NewAccountLargePayment struct {
	Switch
	NewerThanDays int   `json:"newer_than_days"`
	FromAmount    int64 `json:"from_amount"`
}

type Dormant struct {
	Switch
	QuietDays int `json:"quiet_days"`
}

type ShareOfBalance struct {
	Scored
	OverPercent      int `json:"over_percent"`
	LargePoints      int `json:"large_points"`
	LargeOverPercent int `json:"large_over_percent"`
}

type UnusualAmount struct {
	Scored
	TimesUsual    int   `json:"times_usual"`
	AfterPayments int64 `json:"after_payments"`
}

type LoanSentOut struct {
	Timed
	LoanPercent int64 `json:"loan_percent"`
}

type RiskyPayer struct {
	Switch
	FromPoints int `json:"from_points"`
}

type NewPhoneAfterCap struct {
	Timed
	OverBalancePercent int `json:"over_balance_percent"`
}
