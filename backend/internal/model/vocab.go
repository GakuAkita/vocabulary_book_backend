package model

import "time"

type Vocab struct {
	ID               string    `json:"id"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	Word             string    `json:"word"`
	ExampleSentences string    `json:"example_sentences"`
	Comment          string    `json:"comment"`
}

type VocabQuery struct {
	Limit          int
	StartCreatedAt time.Time
	EndCreatedAt   time.Time
	StartUpdatedAt time.Time
	EndUpdatedAt   time.Time
	Text           string
}
