package model

import "time"

type Note struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Text      string    `json:"text"`
}

type NoteQuery struct {
	Limit          int
	StartCreatedAt time.Time
	EndCreatedAt   time.Time
	StartUpdatedAt time.Time
	EndUpdatedAt   time.Time
}
