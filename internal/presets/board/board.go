//go:build crm || kanban || !(crm || kanban || blog || corporate || shop)

// Package board is the shared drag-and-drop board page (kanban boards and the CRM pipeline) and the
// app landing page of both. A single-preset export keeps it only for crm and kanban.
package board

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// BoardColumn is a column of cards on the shared drag-and-drop board page (app.board): kanban
// boards and the CRM pipeline.
type BoardColumn struct {
	ID    string
	Name  string
	Cards []Card
}

// Card is one card on a board.
type Card struct {
	ID    string
	Title string
	Meta  string
	Badge string
	Tone  string
	URL   string
}

// BoardHead names a board.
type BoardHead struct {
	Name        string
	Description string
}

// BoardPage is the data of app.board.
type BoardPage struct {
	Board   BoardHead
	Columns []BoardColumn
	MoveURL string
	AddURL  string
}

// MoveInput is the JSON body ui.js posts when a card is dropped.
type MoveInput struct {
	Task     string `json:"task"`
	Column   string `json:"column"`
	Position int    `json:"position"`
}

// Rules validates a move.
func (f *MoveInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Task, rule.Required, rule.Max(32)),
		rule.Field(&f.Column, rule.Required, rule.Max(64)),
		rule.Field(&f.Position, rule.Min(0), rule.Max(10000)),
	)
}

// Feature is one card of an app landing page.
type Feature struct {
	Icon, Title, Text string
}

// Landing is the data of app.landing.
type Landing struct {
	Features []Feature
	CTALabel string
	CTAURL   string
}
