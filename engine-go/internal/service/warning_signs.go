package service

import (
	"context"

	"fraudengine/internal/logic/cases"
	"fraudengine/internal/model"
	"fraudengine/internal/repository"
)

// warningSigns is how every service reads and adds warning signs.
type warningSigns struct {
	reviews      *repository.ReviewRepository
	transactions repository.Transactions
	now          *inUse
}

// read gives the case of each account, also of those that never had a warning sign.
func (w *warningSigns) read(ctx context.Context, accounts ...string) (map[string]*model.Case, error) {
	saved, err := w.reviews.Read(ctx, accounts...)
	if err != nil {
		return nil, err
	}
	found := make(map[string]*model.Case, len(accounts))
	for _, account := range accounts {
		found[account] = cases.From(account, saved[account], w.now.settings.Review)
	}
	return found, nil
}

// save adds what is new in a transaction of its own. The same clue twice changes nothing.
func (w *warningSigns) save(ctx context.Context, news model.News) error {
	return w.transactions.Run(ctx, func(tx repository.Tx) error { return w.saveIn(ctx, tx, news) })
}

func (w *warningSigns) saveIn(ctx context.Context, tx repository.Tx, news model.News) error {
	if len(news.Signs)+len(news.Background) == 0 {
		return nil
	}
	found, err := w.lock(ctx, tx, news.Account)
	if err != nil {
		return err
	}
	added := cases.Add(news, found, w.now.settings.Review)
	if added.IsEmpty() {
		return nil
	}
	if added.Send {
		return w.reviews.AddSigns(ctx, tx, news.Account, added.Signs, &added.ReviewAt)
	}
	return w.reviews.AddSigns(ctx, tx, news.Account, added.Signs, nil)
}

// lock reads a case that nobody else can change until the transaction ends.
func (w *warningSigns) lock(ctx context.Context, tx repository.Tx, account string) (*model.Case, error) {
	saved, err := w.reviews.Lock(ctx, tx, account)
	if err != nil {
		return nil, err
	}
	return cases.From(account, saved, w.now.settings.Review), nil
}
