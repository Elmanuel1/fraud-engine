package bankfiles

import (
	"context"
	"errors"
	"io"
	"os"
	"time"
)

// source is one file of things that happened, in the order they happened.
type source struct {
	path     string
	columns  []string // the first one has the time
	optional bool
	tell     func(ctx context.Context, at time.Time, found row) error

	rows *table
	at   time.Time
	next row // nil after the last row
}

// inOrder tells what happened first. Of several at the same second, the earlier source goes first.
func inOrder(ctx context.Context, all []*source) (err error) {
	defer func() {
		for _, s := range all {
			err = errors.Join(err, s.close())
		}
	}()
	for _, s := range all {
		if err := s.open(); err != nil {
			return err
		}
	}
	for s := first(all); s != nil; s = first(all) {
		if err := s.rows.wrong(s.tell(ctx, s.at, s.next)); err != nil {
			return err
		}
		if err := s.advance(); err != nil {
			return err
		}
	}
	return nil
}

func first(all []*source) (earliest *source) {
	for _, s := range all {
		if s.next != nil && (earliest == nil || s.at.Before(earliest.at)) {
			earliest = s
		}
	}
	return earliest
}

func (s *source) open() (err error) {
	s.rows, err = open(s.path, s.columns...)
	if s.optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.advance()
}

func (s *source) advance() (err error) {
	s.next, err = s.rows.next()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	s.at, err = s.next.moment(s.columns[0])
	return s.rows.wrong(err)
}

func (s *source) close() error {
	if s.rows == nil {
		return nil
	}
	return s.rows.file.Close()
}
