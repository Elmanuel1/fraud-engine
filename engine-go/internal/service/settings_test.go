package service_test

import (
	"strings"
	"testing"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/service"
)

// noVersions gives a bank that never changed its settings.
func noVersions(t *testing.T) *service.SettingsService {
	t.Helper()
	_, err := db.Migrator.Exec(t.Context(), `TRUNCATE settings_versions RESTART IDENTITY`)
	done(t, err)
	return service.NewSettingsService(known(nil))
}

func act(person string) settings.Act {
	return settings.Act{By: person, At: noon, Note: "too many false alarms"}
}

func holdAt(points int64) map[string]any {
	return map[string]any{"decisions": map[string]any{"hold_at": points}}
}

func ok[T any](t *testing.T) func(T, error) T {
	return func(value T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

// putLive writes and approves a change.
func putLive(t *testing.T, h *service.SettingsService, changes map[string]any) int64 {
	t.Helper()
	id := ok[int64](t)(h.Change(t.Context(), changes, act("ada")))
	done(t, h.Approve(t.Context(), id, act("bola")))
	return id
}

func settingsInUse(t *testing.T, h *service.SettingsService) settings.Settings {
	t.Helper()
	return ok[settings.Settings](t)(h.InUse(t.Context()))
}

func statusOf(t *testing.T, h *service.SettingsService, id int64) settings.Status {
	t.Helper()
	return ok[settings.Version](t)(h.Find(t.Context(), id)).Status
}

func TestOurDefaultsAreInUseUntilAChangeIsApproved(t *testing.T) {
	h := noVersions(t)
	id := ok[int64](t)(h.Change(t.Context(), holdAt(70), act("ada")))
	if got := settingsInUse(t, h).Decisions.HoldAt; got != 60 {
		t.Errorf("a draft is in use: hold_at is %d", got)
	}
	done(t, h.Approve(t.Context(), id, act("bola")))
	if got := settingsInUse(t, h).Decisions.HoldAt; got != 70 {
		t.Errorf("hold_at is %d", got)
	}
}

func TestAVersionKeepsWhoDidWhatAndWhy(t *testing.T) {
	h := noVersions(t)
	first := putLive(t, h, holdAt(70))
	second := putLive(t, h, holdAt(75))
	all := ok[[]settings.Version](t)(h.All(t.Context()))
	if len(all) != 2 || all[0].ID != second || all[1].ID != first {
		t.Fatalf("got %+v", all)
	}
	got := all[0]
	if *got.BasedOn != first || got.WrittenBy != "ada" || *got.DecidedBy != "bola" || !got.WrittenAt.Equal(noon) ||
		got.Note != "too many false alarms" || got.Fingerprint != choices.Fingerprint(settingsInUse(t, h)) || all[1].Status != settings.Replaced {
		t.Errorf("got %+v", got)
	}
}

func TestSomebodyElseMustDecide(t *testing.T) {
	h := noVersions(t)
	id := ok[int64](t)(h.Change(t.Context(), holdAt(70), act("ada")))
	refused(t, h.Approve(t.Context(), id, act("ada")), settings.ErrSamePerson)
	refused(t, h.Reject(t.Context(), id, act("ada")), settings.ErrSamePerson)
	refused(t, h.Approve(t.Context(), id, settings.Act{At: noon}), settings.ErrIncomplete)
	done(t, h.Reject(t.Context(), id, act("bola")))
	refused(t, h.Approve(t.Context(), id, act("bola")), settings.ErrNotDraft)
	refused(t, h.Approve(t.Context(), 99, act("bola")), settings.ErrNotFound)
	if got := statusOf(t, h, id); got != settings.Rejected {
		t.Errorf("got %s", got)
	}
}

func TestADraftOfOlderSettingsMustBeWrittenAgain(t *testing.T) {
	h := noVersions(t)
	onDefaults := ok[int64](t)(h.Change(t.Context(), holdAt(80), act("ada")))
	putLive(t, h, holdAt(70))
	refused(t, h.Approve(t.Context(), onDefaults, act("bola")), settings.ErrOutdated)
	onFirst := ok[int64](t)(h.Change(t.Context(), holdAt(81), act("ada")))
	putLive(t, h, holdAt(72))
	refused(t, h.Approve(t.Context(), onFirst, act("bola")), settings.ErrOutdated)
	if got := settingsInUse(t, h).Decisions.HoldAt; got != 72 || statusOf(t, h, onFirst) != settings.Draft {
		t.Errorf("hold_at is %d", got)
	}
}

func TestOnlyOneOfManyApprovalsAtOnceWins(t *testing.T) {
	h := noVersions(t)
	for _, start := range []string{"on our defaults", "on a live version"} {
		var drafts []int64
		for i := range int64(8) {
			drafts = append(drafts, ok[int64](t)(h.Change(t.Context(), holdAt(71+i), act("ada"))))
		}
		if won := approveAtOnce(t, h, drafts); won != 1 {
			t.Errorf("%s: %d approvals won", start, won)
		}
		putLive(t, h, holdAt(80))
	}
}

func approveAtOnce(t *testing.T, h *service.SettingsService, drafts []int64) (won int) {
	t.Helper()
	results := make(chan error, len(drafts))
	for _, id := range drafts {
		go func() { results <- h.Approve(t.Context(), id, act("bola")) }()
	}
	for range drafts {
		err := <-results
		if err == nil {
			won++
			continue
		}
		refused(t, err, settings.ErrOutdated)
	}
	return won
}

func TestResetGoesBackToOurDefaultsOnceApproved(t *testing.T) {
	h := noVersions(t)
	_, err := h.Reset(t.Context(), act("ada"))
	refused(t, err, settings.ErrNothingNew)
	putLive(t, h, holdAt(70))
	id := ok[int64](t)(h.Reset(t.Context(), act("ada")))
	done(t, h.Approve(t.Context(), id, act("bola")))
	if got := settingsInUse(t, h).Decisions.HoldAt; got != 60 {
		t.Errorf("hold_at is %d", got)
	}
}

func TestRollbackIsInUseAtOnceAndIsANewVersion(t *testing.T) {
	h := noVersions(t)
	first := putLive(t, h, holdAt(70))
	second := putLive(t, h, holdAt(75))
	_, err := h.Rollback(t.Context(), second, act("ada"))
	refused(t, err, settings.ErrNeverReplaced)
	id := ok[int64](t)(h.Rollback(t.Context(), first, act("ada")))
	got := ok[settings.Version](t)(h.Find(t.Context(), id))
	if settingsInUse(t, h).Decisions.HoldAt != 70 || got.Source != settings.Rollback || *got.BasedOn != second || statusOf(t, h, second) != settings.Replaced ||
		got.Note != "Back to version 1: too many false alarms" {
		t.Errorf("got %+v", got)
	}
}

func TestOneSettingCanBeBroughtBackAlone(t *testing.T) {
	h := noVersions(t)
	first := putLive(t, h, holdAt(70))
	putLive(t, h, map[string]any{"decisions": map[string]any{"hold_at": int64(75), "block_at": int64(95)}})
	id := ok[int64](t)(h.BringBackOne(t.Context(), "decisions.hold_at", first, act("ada")))
	if statusOf(t, h, id) != settings.Draft {
		t.Error("it did not wait for a second person")
	}
	done(t, h.Approve(t.Context(), id, act("bola")))
	if got := settingsInUse(t, h).Decisions; got.HoldAt != 70 || got.BlockAt != 95 {
		t.Errorf("got %+v", got)
	}
}

func TestABadChangeIsNotWritten(t *testing.T) {
	h := noVersions(t)
	_, err := h.Change(t.Context(), holdAt(5), act("ada"))
	if err == nil || !strings.Contains(err.Error(), "decisions.hold_at must be from 30 to 100") {
		t.Errorf("got %v", err)
	}
	_, err = h.Change(t.Context(), holdAt(70), settings.Act{By: "ada", At: noon})
	refused(t, err, settings.ErrIncomplete)
	if all := ok[[]settings.Version](t)(h.All(t.Context())); len(all) != 0 {
		t.Errorf("got %+v", all)
	}
}
