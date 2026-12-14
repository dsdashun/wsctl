package model

import "time"

type LayerRole string

const (
	LayerActive     LayerRole = "active"
	LayerRecord     LayerRole = "record"
	LayerHistorical LayerRole = "historical"
)

type DocumentRef struct {
	Path string
	Line int
	Col  int
}

type LayerDoc struct {
	Path         string
	LayerID      string
	Role         LayerRole
	ID           string
	Title        string
	Summary      string
	Status       string
	Created      time.Time
	Updated      time.Time
	BasedOn      []DocumentRef
	Supersedes   []string
	SupersededBy string
	Body         string
}

type DriftNotice struct {
	Plan     string    `json:"plan"`
	Upstream string    `json:"upstream"`
	Updated  time.Time `json:"updated"`
}
