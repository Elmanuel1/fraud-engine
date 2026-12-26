package model

// Forest is what was learned from past fraud: many small decision trees, trained in Python. It is never changed.
type Forest struct {
	Facts       []string       `json:"facts"`        // the names of the numbers the trees read, in order
	LearnedWith map[string]any `json:"learned_with"` // the settings those numbers were made with
	Trees       []Tree         `json:"trees"`
}

// Tree has one list for each question, with one entry for each node. A leaf has no left or right (-1) and no fact (-1).
type Tree struct {
	Left      []int     `json:"left"`
	Right     []int     `json:"right"`
	Fact      []int     `json:"fact"`
	Threshold []float64 `json:"threshold"`
	Fraud     []float64 `json:"fraud"`
}
