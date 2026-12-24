package cases

import "fraudengine/internal/model"

// CheckAnswer refuses an answer without a verdict, a name or a reason.
func CheckAnswer(a model.Answer) error {
	if a.Verdict != model.Mule && a.Verdict != model.Honest {
		return model.ErrNoVerdict
	}
	if a.By == "" || a.Note == "" {
		return model.ErrAnswerIncomplete
	}
	return nil
}

// SameAnswer compares times as the database keeps them, in microseconds.
func SameAnswer(a, b model.Answer) bool {
	return a.Verdict == b.Verdict && a.By == b.By && a.Note == b.Note && a.At.UnixMicro() == b.At.UnixMicro()
}
