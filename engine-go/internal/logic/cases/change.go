package cases

import (
	"slices"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

// Change is a case with what is not saved yet.
type Change struct {
	*model.Case
	Signs  []model.SavedSign
	Send   bool // to a person
	review settings.Review
}

// Add works out what is new. The same clue twice changes nothing.
func Add(news model.News, to *model.Case, review settings.Review) *Change {
	c := &Change{Case: to, review: review}
	for _, seen := range news.Signs {
		c.watch(news.At, seen)
	}
	c.remember(news)
	return c
}

// IsEmpty says whether there is nothing to save.
func (c *Change) IsEmpty() bool { return len(c.Signs) == 0 && !c.Send }

func (c *Change) watch(at time.Time, seen model.Seen) {
	var fresh []string
	for _, id := range seen.In {
		if clue := (model.Clue{Kind: seen.Kind, ID: id}); !c.Considered[clue] {
			c.Considered[clue] = true
			fresh = append(fresh, id)
			c.save(seen.Sign, model.AsSign, id, at)
		}
	}
	if len(fresh) == 0 {
		return
	}
	if !c.Exists() {
		c.OpenedAt = at
	}
	see(c.Case, at, seen.Sign)
	// A payment can give a sign and be reported later, so its id alone would not be unique.
	c.count(at, c.Background, seen.Kind+" "+fresh[0])
}

// remember keeps the background facts whose reason is new.
func (c *Change) remember(news model.News) {
	facts := OneOfEachKind(news.Background)
	for _, fact := range facts {
		if !slices.Contains(c.Background, fact) {
			c.Background = put(c.Background, fact)
			c.save(fact, model.Remembered, news.Payment, news.At)
		}
	}
	if hasStrongSign(c.Case, c.review) {
		c.count(news.At, facts, news.Payment)
	}
}

// count adds background facts to an account with a strong sign, and sends it to a person when there are enough signs.
func (c *Change) count(at time.Time, facts []model.Sign, seenIn string) {
	strong := hasStrongSign(c.Case, c.review)
	for _, fact := range facts {
		if strong && !slices.Contains(c.Case.Signs, fact) {
			c.Case.Signs = put(c.Case.Signs, fact)
			c.save(fact, model.Counted, seenIn, at)
		}
	}
	c.Send = reviewIfEnough(c.Case, c.review, at) || c.Send
}

func (c *Change) save(sign model.Sign, standing model.Standing, seenIn string, at time.Time) {
	c.Signs = append(c.Signs, model.SavedSign{Sign: sign, Standing: standing, SeenIn: seenIn, At: at})
}
