package main

import (
	"sync/atomic"
	"time"
)

type Player struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Stack         float64 `json:"stack"`
	canAct        bool
	timebank      time.Duration
	sittingOut    bool
	Hand          []Card `json:"hand"`
	pendingAction chan Action
	currentBet    float64
	potCommitment float64
	folded        bool
	savedStack    float64     // how much of the stack the ledger already accounts for (starts as the buy in)
	leaving       atomic.Bool // asked to leave during a hand; removed when it finishes
	nextEmoteAt   time.Time
	emoteUntil    time.Time
	emoteText     string
	emoteAudio    string
	ShowCards     bool
}

func newPlayer(id string, name string, stack float64) *Player {
	return &Player{
		ID:            id,
		Name:          name,
		Stack:         stack,
		sittingOut:    true,
		canAct:        true,
		timebank:      time.Second * 60,
		pendingAction: make(chan Action, 1),
		currentBet:    0,
		potCommitment: 0,
		folded:        false,
		savedStack:    stack,
	}
}

func getPlayerFromID(id string, players []*Player) *Player {
	for _, p := range players {
		if p.ID == id {
			return p
		}
	}
	return nil
}
