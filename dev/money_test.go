package main

import (
	"strings"
	"testing"
)

// 1.1 - 0.1 and friends don't come out exact in floating point
func TestAllInMessagesAndStacksAreWholeCents(t *testing.T) {
	one := 0.0
	for i := 0; i < 10; i++ {
		one += 0.1 // 0.9999999999999999
	}
	p := &Player{ID: "x", Name: "X", Stack: one, pendingAction: make(chan Action, 1)}
	h := &Hand{Players: []*Player{p}, currentBet: 5, avaliableActions: []string{"raise"}}
	handleAction(h, Action{PlayerID: "x", Action: "raise", Amount: 1})

	if !strings.HasSuffix(h.currentActionMessage, "for 1.00") {
		t.Errorf("message = %q", h.currentActionMessage)
	}
	if p.Stack != 0 || p.currentBet != 1 || p.potCommitment != 1 || h.pot != 1 {
		t.Errorf("stack %v bet %v committed %v pot %v", p.Stack, p.currentBet, p.potCommitment, h.pot)
	}
}

func TestFormatMoney(t *testing.T) {
	if got := formatMoney(1.00000001); got != "1.00" {
		t.Errorf("formatMoney = %q", got)
	}
}
