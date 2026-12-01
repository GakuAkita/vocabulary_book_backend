package model

import "time"

type Note struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Text      string    `json:"text"`
}

type NoteQuery struct {
	Limit          int
	StartCreatedAt time.Time
	EndCreatedAt   time.Time
	StartUpdatedAt time.Time
	EndUpdatedAt   time.Time
}
