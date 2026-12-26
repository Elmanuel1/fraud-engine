package repository

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"fraudengine/internal/model"
)

func TestTheLatestPaymentsAreInAndOutTogether(t *testing.T) {
	r := empty(t)
	for i, p := range []model.Payment{
		{Source: "Ada", Dest: "Bola", Amount: 1, Kind: model.Transfer},
		{Source: "Bola", Dest: "Chidi", Amount: 2, Kind: model.Transfer},
		{Source: "Ada", Dest: "Bola", Amount: 3, Kind: model.Loan},
		{Source: "Bola", Dest: "a shop", Amount: 4, Kind: "POS"},
		{Source: "Bola", Dest: "CASH", Amount: 5, Kind: model.CashOut},
		{Source: "Ada", Dest: "Bola", Amount: 6, Kind: model.Transfer},
		{Source: "Ada", Dest: "Chidi", Amount: 7, Kind: model.Transfer},
	} {
		p.Txn, p.At = strconv.Itoa(i), noon.Add(time.Duration(i)*time.Hour)
		must(t, saveWith(t.Context(), r, p, p.Kind == model.CashOut, func(Tx, model.Before) error { return nil }))
	}
	for most, want := range map[int][]model.Movement{
		3:  {{Amount: 6}, {Amount: 5, Sent: true, PassedOn: true}, {Amount: 2, Sent: true}},
		50: {{Amount: 6}, {Amount: 5, Sent: true, PassedOn: true}, {Amount: 2, Sent: true}, {Amount: 1}},
	} {
		found, err := r.Payments.Latest(t.Context(), []string{"Bola", "nobody"}, most)
		must(t, err)
		got := found["Bola"]
		for i := range got {
			if hour := got[i].At.Sub(noon).Hours(); int64(hour)+1 != got[i].Amount {
				t.Errorf("payment of %d at hour %v", got[i].Amount, hour)
			}
			got[i].At = time.Time{}
		}
		if !reflect.DeepEqual(got, want) || len(found["nobody"]) != 0 {
			t.Errorf("latest %d: got %+v", most, found)
		}
	}
}

// In the same second, the one that arrived last is the latest.
func TestPaymentsInOneSecondGoByArrival(t *testing.T) {
	r := empty(t)
	for i := range 3 {
		save(t, r, transfer(strconv.Itoa(i), "Ada", "Bola", int64(i), 0))
	}
	found, err := r.Payments.Latest(t.Context(), []string{"Ada"}, 1)
	must(t, err)
	if got := found["Ada"]; len(got) != 1 || got[0].Amount != 2 {
		t.Errorf("got %+v", got)
	}
}
