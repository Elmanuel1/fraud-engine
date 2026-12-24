package service

import (
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

var noon = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

func sign(kind string) model.Sign { return model.Sign{Kind: kind, Reason: "because of " + kind} }

func TestTwoKindsOfSignSendAnAccountToAPerson(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignDormant), "t1")
	if found := w.watch("A", noon, sign(model.SignDormant), "t2"); found.Waiting() || !found.WatchedFrom.Equal(noon) {
		t.Errorf("one kind of sign gave %+v", found)
	}
	later := noon.Add(time.Hour)
	if found := w.watch("A", later, sign(model.SignReport), "t3"); !found.Waiting() || !found.ReviewAt.Equal(later) || !found.OpenedAt.Equal(noon) {
		t.Errorf("got %+v", found)
	}
}

func TestTheSameEvidenceTwiceChangesNothing(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignRing), "B", "C")
	if found := w.watch("A", noon.Add(time.Hour), sign(model.SignRing), "C"); !found.WatchedFrom.Equal(noon) {
		t.Errorf("watched from %v", found.WatchedFrom)
	}
	if found := w.watch("A", noon.Add(time.Hour), sign(model.SignRing), "C", "D"); !found.WatchedFrom.Equal(noon.Add(time.Hour)) {
		t.Error("a new member of the ring was missed")
	}
	if rows := w.number(`SELECT count(*) FROM warning_signs`); rows != 3 {
		t.Errorf("%d rows for three members", rows)
	}
}

func TestBackgroundCountsOnlyNextToAStrongSign(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignDormant), "t1")
	if w.remember("A", noon, sign(model.SignManyAccounts)).Waiting() {
		t.Error("background counted next to a weak sign")
	}
	if w.remember("B", noon, sign(model.SignManyAccounts)).Exists() {
		t.Error("background alone put an account on watch")
	}
	if !w.watch("B", noon, sign(model.SignReport), "t2").Waiting() {
		t.Error("background did not count next to a strong sign")
	}
	w.watch("C", noon, sign(model.SignReport), "t3")
	found := w.remember("C", noon, sign(model.SignOutgrown))
	if !slices.Equal(cases.Kinds(found), []string{model.SignReport, model.SignOutgrown}) || !found.Waiting() {
		t.Errorf("got %+v", found)
	}
}

func TestAnHonestAccountNeedsSomethingNew(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignReport), "t1")
	w.watch("A", noon, sign(model.SignRing), "B")
	w.close("A", model.Honest)
	found := w.watch("A", noon, sign(model.SignReport), "t1")
	if len(found.Signs) != 0 || found.Verdict != model.Honest || !found.WatchedFrom.IsZero() || found.Waiting() {
		t.Errorf("old evidence reopened the case: %+v", found)
	}
	if found := w.watch("A", noon, sign(model.SignReport), "t2"); found.Verdict != model.Open || len(found.Signs) != 1 {
		t.Errorf("new evidence was ignored: %+v", found)
	}
	if found := w.watch("A", noon, sign(model.SignRing), "C"); !found.Waiting() {
		t.Errorf("a second review was not asked for: %+v", found)
	}
}

// Payment t1 gives a sign, and is reported after a person cleared the account. The background fact then counts twice.
func TestBackgroundCountsAgainAfterAnHonestAnswer(t *testing.T) {
	w := ours(t)
	w.remember("A", noon, sign(model.SignManyAccounts))
	w.watch("A", noon, sign(model.SignRing), "t1")
	w.close("A", model.Honest)
	if found := w.watch("A", noon, sign(model.SignReport), "t1"); !slices.Equal(cases.Kinds(found), []string{model.SignReport, model.SignManyAccounts}) {
		t.Errorf("got %+v", found)
	}
}

func TestAMuleStaysOnWatchButNoLongerWaits(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignReport), "t1")
	w.watch("A", noon, sign(model.SignRing), "B")
	w.close("A", model.Mule)
	if found := w.watch("A", noon, sign(model.SignReport), "t2"); found.Waiting() || len(found.Signs) != 2 || found.Verdict != model.Mule {
		t.Errorf("got %+v", found)
	}
}

func TestAnAnswerIsSavedWithWhoWhenAndWhy(t *testing.T) {
	w := ours(t)
	w.watch("A", noon, sign(model.SignReport), "t1")
	w.watch("A", noon, sign(model.SignRing), "B")
	answer := model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon.Add(time.Hour), Note: "a shop with many customers"}
	w.must(w.reviews.Answer(t.Context(), "A", answer))
	w.must(w.reviews.Answer(t.Context(), "A", answer))
	if got := w.find("A").Answer; !cases.SameAnswer(got, answer) {
		t.Errorf("got %+v", got)
	}
	if rows := w.number(`SELECT count(*) FROM reviews WHERE last_sign_id = 2`); rows != 1 {
		t.Errorf("%d answers", rows)
	}
}

func TestAWrongAnswerIsRefused(t *testing.T) {
	w := ours(t)
	good := model.Answer{Verdict: model.Honest, By: "Ngozi", At: noon, Note: "a shop"}
	if err := w.reviews.Answer(t.Context(), "A", good); !errors.Is(err, model.ErrNoCase) {
		t.Errorf("got %v", err)
	}
	w.watch("A", noon, sign(model.SignReport), "t1")
	for want, answers := range map[error][]model.Answer{
		model.ErrNoVerdict:        {{Verdict: "perhaps", By: "Ngozi", At: noon, Note: "a shop"}, {Verdict: model.Open, By: "Ngozi", At: noon, Note: "a shop"}},
		model.ErrAnswerIncomplete: {{Verdict: model.Honest, By: "", At: noon, Note: "a shop"}, {Verdict: model.Honest, By: "Ngozi", At: noon, Note: ""}},
	} {
		for _, answer := range answers {
			if err := w.reviews.Answer(t.Context(), "A", answer); !errors.Is(err, want) {
				t.Errorf("%+v: got %v", answer, err)
			}
		}
	}
	if w.find("A").Verdict != model.Open {
		t.Error("a refused answer was saved")
	}
}

func TestOtherSettingsLeaveOldCasesAsTheyWere(t *testing.T) {
	w := ours(t)
	w.remember("A", noon, sign(model.SignManyAccounts))
	w.watch("A", noon, sign(model.SignReport), "t1")
	w.reviews.signs.now.settings.Review = settings.Review{SignsNeeded: 9}
	if found := w.find("A"); !found.Waiting() || len(found.Signs) != 2 {
		t.Errorf("got %+v", found)
	}
}

// Many servers see something about one account at once. Each sign counts, and one review is asked for.
func TestTwoServersAddASignAtOnce(t *testing.T) {
	const servers = 20
	w := ours(t)
	kinds := []string{model.SignReport, model.SignRing, model.SignDormant}
	all := sync.WaitGroup{}
	for i := range servers {
		all.Go(func() {
			server := serverWith(w.reviews.signs.now.settings.Review)
			news := model.News{Account: "A", At: noon, Signs: []model.Seen{{Sign: sign(kinds[i%3]), In: []string{"t" + strconv.Itoa(i), "the same"}}},
				Background: []model.Sign{sign(model.SignManyAccounts)}, Payment: "t" + strconv.Itoa(i)}
			if err := server.signs.save(t.Context(), news); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	found := w.find("A")
	if signs := w.number(`SELECT count(*) FROM warning_signs WHERE standing = 'SIGN'`); signs != servers+3 || len(found.Signs) != 4 || !found.Waiting() {
		t.Errorf("%d signs saved: %+v", signs, found)
	}
	if reviews := w.number(`SELECT count(*) FROM reviews`); reviews != 1 {
		t.Errorf("%d reviews", reviews)
	}
}
