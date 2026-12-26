package service

import (
	"testing"
	"time"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/postgrestest"
	"fraudengine/internal/repository"
)

// DB is for every test of this package.
var DB postgrestest.Database

func TestMain(m *testing.M) { postgrestest.Main(m, "../../flyway", &DB) }

// watching is one server. Every call reads the database again, so nothing depends on what it did before.
type watching struct {
	*testing.T
	reviews    *ReviewService
	remembered int
	answers    time.Duration
}

func empty(t *testing.T, review settings.Review) *watching {
	t.Helper()
	if _, err := DB.Migrator.Exec(t.Context(), `TRUNCATE warning_signs, reviews, doubted_payments RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return &watching{T: t, reviews: serverWith(review)}
}

func serverWith(review settings.Review) *ReviewService {
	s := New(settings.Settings{Review: review}, repository.New(DB.Engine, nil), nil)
	return s.Reviews
}

func ours(t *testing.T) *watching {
	t.Helper()
	s, err := choices.Default()
	if err != nil {
		t.Fatal(err)
	}
	return empty(t, s.Review)
}

func (w *watching) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *watching) find(account string) *model.Case {
	w.Helper()
	found, err := w.reviews.signs.read(w.Context(), account)
	w.must(err)
	return found[account]
}

func (w *watching) watch(account string, at time.Time, sign model.Sign, seenIn ...string) *model.Case {
	w.Helper()
	w.must(w.reviews.signs.save(w.Context(), model.News{Account: account, At: at, Signs: []model.Seen{{Sign: sign, In: seenIn}}}))
	return w.find(account)
}

// remember gives each fact a payment of its own.
func (w *watching) remember(account string, at time.Time, facts ...model.Sign) *model.Case {
	w.Helper()
	w.remembered++
	w.must(w.reviews.signs.save(w.Context(), model.News{Account: account, At: at, Background: facts, Payment: "payment " + time.Duration(w.remembered).String()}))
	return w.find(account)
}

func (w *watching) close(account string, verdict model.Verdict) {
	w.Helper()
	w.answers++
	w.must(w.reviews.Answer(w.Context(), account, model.Answer{Verdict: verdict, By: "Ngozi", At: noon.Add(w.answers * time.Second), Note: "called the customer"}))
}

func (w *watching) number(query string) (n int) {
	w.Helper()
	w.must(DB.Engine.QueryRow(w.Context(), query).Scan(&n))
	return n
}
