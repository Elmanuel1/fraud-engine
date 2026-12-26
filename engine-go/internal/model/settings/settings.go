// Package settings holds what the bank chose, on top of our defaults. defaults.toml in logic/choices explains every value.
package settings

// Settings are never changed after loading. Other values are other Settings.
type Settings struct {
	Country        Country        `json:"country"`
	Decisions      Decisions      `json:"decisions"`
	LearnedModel   LearnedModel   `json:"learned_model"`
	Amounts        Amounts        `json:"amounts"`
	CustomerTypes  CustomerTypes  `json:"customer_types"`
	Review         Review         `json:"review"`
	Rules          Rules          `json:"rules"`
	Combining      Combining      `json:"combining"`
	PassingOn      PassingOn      `json:"passing_on"`
	Graph          Graph          `json:"graph"`
	MoneyTrail     MoneyTrail     `json:"money_trail"`
	MoneyChain     MoneyChain     `json:"money_chain"`
	PaymentPattern PaymentPattern `json:"payment_pattern"`
	PaymentHistory PaymentHistory `json:"payment_history"`
	SecondOpinion  SecondOpinion  `json:"second_opinion"`

	values map[string]any
}

type Country struct {
	Currency         string   `json:"currency"`
	SmallUnits       int64    `json:"small_units"`
	AdultYears       int      `json:"adult_years"`
	NewPhoneCapHours int      `json:"new_phone_cap_hours"`
	TimeZone         TimeZone `json:"time_zone"`
}

type Decisions struct {
	VerifyAt  int `json:"verify_at"`
	HoldAt    int `json:"hold_at"`
	BlockAt   int `json:"block_at"`
	HoldHours int `json:"hold_hours"`
}

type LearnedModel struct {
	WarnPercent  int `json:"warn_percent"`
	AgreePercent int `json:"agree_percent"`
	StopPercent  int `json:"stop_percent"`
}

type Amounts struct {
	SmallestPayment  int64 `json:"smallest_payment_amount"`
	SmallestIncoming int64 `json:"smallest_incoming_amount"`
}

// SmallestPayment is in the small unit of the currency, as payments are.
func (s Settings) SmallestPayment() int64 { return s.Amounts.SmallestPayment * s.Country.SmallUnits }

// SmallestIncoming is in the small unit of the currency too.
func (s Settings) SmallestIncoming() int64 { return s.Amounts.SmallestIncoming * s.Country.SmallUnits }

type CustomerTypes struct {
	Business []string `json:"business"`
	Student  []string `json:"student"`
}

type Review struct {
	SignsNeeded int      `json:"signs_needed"`
	StrongSigns []string `json:"strong_signs"`
}

// The sections about how the engine looks at money and connections.

type Combining struct {
	ControlSignsToStop int `json:"control_signs_to_stop"`
}

type PassingOn struct {
	WithinHours        int   `json:"within_hours"`
	LeastAmount        int64 `json:"least_amount"`
	LeastPercent       int64 `json:"least_percent"`
	SuspiciousPayments int   `json:"suspicious_payments"`
	ScoringPayments    int   `json:"scoring_payments"`
	SharePercent       int   `json:"share_percent"`
}

type Graph struct {
	RecentPayments  int `json:"recent_payments"`
	LinksOfEachKind int `json:"links_of_each_kind"`
	LargestRing     int `json:"largest_ring"`
}

type MoneyTrail struct {
	Steps           int `json:"steps"`
	Days            int `json:"days"`
	Widest          int `json:"widest"`
	FadePercent     int `json:"fade_percent"`
	InReviewPercent int `json:"in_review_percent"`
	WatchedPercent  int `json:"watched_percent"`
}

type MoneyChain struct {
	WithinHours  int   `json:"within_hours"`
	LeastPercent int64 `json:"least_percent"`
	MostPercent  int64 `json:"most_percent"`
	MostPayments int   `json:"most_payments"`
}

type PaymentPattern struct {
	Days               int   `json:"days"`
	FarAboveUsualTimes int   `json:"far_above_usual_times"`
	UsualAfterPayments int   `json:"usual_after_payments"`
	SimilarSizePercent int   `json:"similar_size_percent"`
	SteadyingAmount    int64 `json:"steadying_amount"`
}

type PaymentHistory struct {
	Days             int `json:"days"`
	ShortWindowHours int `json:"short_window_hours"`
	LongWindowHours  int `json:"long_window_hours"`
	LongAgoDays      int `json:"long_ago_days"`
	MostPayments     int `json:"most_payments"`
}

type SecondOpinion struct {
	WaitHours   int `json:"wait_hours"`
	RecentDays  int `json:"recent_days"`
	HistoryDays int `json:"history_days"`
	YesPercent  int `json:"yes_percent"`
}
