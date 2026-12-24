package facts

import "fraudengine/internal/model"

// chain says how far the money has come, and how far money that recently reached both accounts had.
func (m Maker) chain(k Known) map[string]float64 {
	within := " longest chain in " + short(m.settings.MoneyChain.WithinHours)
	return map[string]float64{
		"chain length":    float64(m.chains.Length(k.Payment.Amount, k.Around.Sender.Arrived)),
		sender + within:   longest(k.Around.Sender.Arrived),
		receiver + within: longest(k.Around.Receiver.Arrived),
	}
}

func longest(arrived []model.Arrived) float64 {
	length := 0
	for _, one := range arrived {
		length = max(length, one.ChainLength)
	}
	return float64(length)
}
