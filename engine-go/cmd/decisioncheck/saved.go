package main

import (
	"context"
	"fmt"
	"time"

	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/postgrestest"
)

// savedCheck works out again what is saved with each payment, by a plain search through all payments in memory.
type savedCheck struct {
	settings settings.Settings
	want     map[string]saved
	received map[string][]arrived
	paid     map[[2]string]bool
	sent     map[string]average
}

type saved struct {
	chainLength int
	newPayer    bool
	timesUsual  float64
}

type arrived struct {
	model.Payment
	chainLength int
}

type average struct{ count, total int64 }

func newSavedCheck(s settings.Settings) savedCheck {
	return savedCheck{s, map[string]saved{}, map[string][]arrived{}, map[[2]string]bool{}, map[string]average{}}
}

func (c savedCheck) add(p model.Payment) {
	pair, before := [2]string{p.Source, p.Dest}, c.sent[p.Source]
	want := saved{chainLength: c.chainLength(p), newPayer: !c.paid[pair], timesUsual: 1}
	if before.count >= int64(c.settings.PaymentPattern.UsualAfterPayments) && before.total > 0 {
		want.timesUsual = float64(p.Amount*before.count) / float64(before.total)
	}
	c.want[p.Txn], c.paid[pair] = want, true
	c.sent[p.Source] = average{before.count + 1, before.total + p.Amount}
	c.received[p.Dest] = append(c.received[p.Dest], arrived{p, want.chainLength})
}

func (c savedCheck) chainLength(p model.Payment) int {
	length, all, limits := 1, c.received[p.Source], c.settings.MoneyChain
	for _, a := range all[max(0, len(all)-limits.MostPayments):] {
		recent := p.At.Sub(a.At) <= time.Duration(limits.WithinHours)*time.Hour
		if recent && p.Amount*100 >= a.Amount*limits.LeastPercent && p.Amount*100 <= a.Amount*limits.MostPercent {
			length = max(length, a.chainLength+1)
		}
	}
	return length
}

func (c savedCheck) compare(ctx context.Context, db postgrestest.Database) error {
	rows, err := db.Engine.Query(ctx, `SELECT payment_id, chain_length, new_payer, times_usual FROM payments`)
	if err != nil {
		return err
	}
	defer rows.Close()
	found, differ, lengths := 0, 0, map[int]int{}
	for rows.Next() {
		var id string
		var got saved
		if err := rows.Scan(&id, &got.chainLength, &got.newPayer, &got.timesUsual); err != nil {
			return err
		}
		found++
		lengths[got.chainLength]++
		if got != c.want[id] {
			differ++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	fmt.Printf("saved with each payment: %d payments, %d different; chain lengths: %v\n", found, differ, lengths)
	if differ > 0 || found != len(c.want) {
		return fmt.Errorf("%d of %d payments saved, %d of them different", found, len(c.want), differ)
	}
	return nil
}
