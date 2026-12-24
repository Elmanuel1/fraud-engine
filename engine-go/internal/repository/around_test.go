package repository

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"fraudengine/internal/model"
)

const day = 24 * time.Hour

func TestWhatIsAroundAPayment(t *testing.T) {
	r, ctx := empty(t), t.Context()
	must(t, r.Customers.Add(ctx, "Ada", model.Profile{OpenedAt: noon, Segment: "student"}))
	must(t, r.Customers.UsedPhone(ctx, "Abu", "Ada's phone", noon))
	must(t, r.Customers.UsedPhone(ctx, "Ada", "Ada's phone", noon.Add(time.Hour)))
	must(t, r.Customers.UsedPhone(ctx, "Bola", "Bola's phone", noon))
	shop := transfer("3", "Ada", "Bola", 50, 3*time.Hour)
	shop.Kind = "POS"
	for _, p := range []model.Payment{transfer("1", "Ada", "Bola", 100, time.Hour), transfer("2", "Chidi", "Ada", 700, 2*time.Hour), shop,
		transfer("4", "Bola", "Chidi", 60, 4*time.Hour), transfer("later", "Ada", "Bola", 1, 6*time.Hour),
		transfer("to another", "Ada", "Chidi", 900, 7*time.Hour)} {
		save(t, r, p)
	}
	got, err := r.Payments.Around(ctx, transfer("5", "Ada", "Bola", 10, 5*time.Hour), model.Reach{Within: 4 * time.Hour, Most: 10}, chains.Arrived)
	must(t, err)
	at := func(hours int) time.Time { return noon.Add(time.Duration(hours) * time.Hour) }
	if want := (model.Sent{Count: 3, Total: 151, Largest: 100}); got.Between != want {
		t.Errorf("between them: %+v", got.Between)
	}
	if !got.PhoneSeen.Equal(at(1)) || !got.Sender.OpenedAt.Equal(noon) || got.Receiver.IsOurs() || !got.Receiver.LastPayment.Equal(at(6)) {
		t.Errorf("got %+v", got)
	}
	first := model.Paid{At: at(1), Amount: 100, Other: "Bola", NewPayer: true, TimesUsual: 1}
	second := model.Paid{At: at(3), Amount: 50, Other: "Bola", TimesUsual: 1}
	if sent := inUTC(got.Sender.Paid[model.Out]); !reflect.DeepEqual(sent, []model.Paid{first, second}) {
		t.Errorf("Ada sent %+v", sent)
	}
	if received := inUTC(got.Sender.Paid[model.In]); len(received) != 1 || received[0].Other != "Chidi" || received[0].Amount != 700 {
		t.Errorf("Ada received %+v", received)
	}
	if want := []model.Arrived{{Amount: 50, ChainLength: 1}, {Amount: 100, ChainLength: 1}}; !reflect.DeepEqual(got.Receiver.Arrived, want) {
		t.Errorf("arrived at Bola: %+v", got.Receiver.Arrived)
	}
}

func inUTC(paid []model.Paid) []model.Paid {
	for i := range paid {
		paid[i].At = paid[i].At.UTC()
	}
	return paid
}

func TestAPhoneNobodyNamedWasNeverSeen(t *testing.T) {
	r, p := empty(t), transfer("1", "Ada", "Bola", 100, 0)
	p.Device = ""
	got, err := r.Payments.Around(t.Context(), p, chains.Arrived, chains.Arrived)
	if err != nil || !got.PhoneSeen.IsZero() || !got.Sender.LastPayment.IsZero() {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestTheLatestPaymentsOfSeveralAccounts(t *testing.T) {
	r := empty(t)
	for i := range 4 {
		save(t, r, transfer(strconv.Itoa(i), "Ada", "Bola", int64(i), time.Duration(i)*day))
	}
	of := [model.BothWays][]string{model.Out: {"Ada", "Chidi"}, model.In: {"Bola"}}
	got, err := r.Payments.Paid(t.Context(), of, noon.Add(3*day), model.Reach{Within: 2 * day, Most: 2})
	must(t, err)
	amounts := func(paid []model.Paid) (all []int64) {
		for _, one := range paid {
			all = append(all, one.Amount)
		}
		return all
	}
	if out, in := amounts(got[model.Out]["Ada"]), amounts(got[model.In]["Bola"]); !reflect.DeepEqual(out, []int64{2, 3}) || !reflect.DeepEqual(in, out) {
		t.Errorf("Ada sent %v, and Bola received %v", out, in)
	}
	if chidi, asked := got[model.Out]["Chidi"]; !asked || len(chidi) != 0 {
		t.Errorf("Chidi sent %v", chidi)
	}
	got, err = r.Payments.Paid(t.Context(), of, noon.Add(3*day), model.Reach{Within: 2 * day, Most: 10})
	must(t, err)
	if out := amounts(got[model.Out]["Ada"]); !reflect.DeepEqual(out, []int64{1, 2, 3}) {
		t.Errorf("exactly two days back is included: %v", out)
	}
}
