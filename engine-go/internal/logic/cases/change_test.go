package cases

import (
	"testing"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

func TestACaseOpensWithItsFirstSignAndNotTheNext(t *testing.T) {
	first := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := From("Bola", model.CaseHistory{}, settings.Review{})
	for i, payment := range []string{"1", "2"} {
		sign := model.Seen{Sign: model.Sign{Kind: model.SignReport}, In: []string{payment}}
		Add(model.News{Account: "Bola", At: first.Add(time.Duration(i) * time.Hour), Signs: []model.Seen{sign}}, c, settings.Review{})
	}
	if !c.OpenedAt.Equal(first) || !c.WatchedFrom.After(first) {
		t.Errorf("opened at %v and watched from %v", c.OpenedAt, c.WatchedFrom)
	}
}
