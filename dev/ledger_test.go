package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

// useTempLedger runs the test in an empty folder so the real ledger is never touched
func useTempLedger(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("static", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("static/ledger.json", []byte(`{"ledger":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readLedger(t *testing.T) map[string]float64 {
	var doc struct {
		Ledger []struct {
			ID  string  `json:"id"`
			Net float64 `json:"net_profit"`
		} `json:"ledger"`
	}
	b, err := os.ReadFile("static/ledger.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	nets := map[string]float64{}
	for _, e := range doc.Ledger {
		nets[e.ID] = e.Net
	}
	return nets
}

func wantNets(t *testing.T, want map[string]float64) {
	t.Helper()
	got := readLedger(t)
	total := 0.0
	for _, v := range got {
		total += v
	}
	if math.Abs(total) > 1e-9 {
		t.Errorf("ledger total = %v, want 0 (%v)", total, got)
	}
	for id, v := range want {
		if math.Abs(got[id]-v) > 1e-9 {
			t.Errorf("ledger[%s] = %v, want %v", id, got[id], v)
		}
	}
}

func TestLedgerKeepsRunningTotal(t *testing.T) {
	useTempLedger(t)
	updateLedger("A", "a", 50, 40) // A +10
	updateLedger("B", "b", 30, 40) // B -10
	updateLedger("A", "a", 35, 40) // A -5 in a second session
	updateLedger("C", "c", 45, 40) // C +5
	wantNets(t, map[string]float64{"a": 5, "b": -10, "c": 5})
}

func TestLedgerNotOverwrittenWhenUnreadable(t *testing.T) {
	useTempLedger(t)
	os.WriteFile("static/ledger.json", []byte("not json"), 0o644)
	p := newPlayer("a", "A", 40)
	p.Stack = 45
	saveToLedger(p)
	if b, _ := os.ReadFile("static/ledger.json"); string(b) != "not json" {
		t.Errorf("unreadable ledger was overwritten: %s", b)
	}
	if p.savedStack != 40 {
		t.Errorf("savedStack = %v, the unsaved change must be kept", p.savedStack)
	}
}

// send runs a command against a running room, like the HTTP handlers do
func send(t *testing.T, r *Room, c Command) error {
	t.Helper()
	c.reply = make(chan error, 1)
	r.commandChan <- c
	select {
	case err := <-c.reply:
		return err
	case <-time.After(2 * time.Second):
		t.Fatalf("no reply to %s", c.Kind)
		return nil
	}
}

func state(t *testing.T, r *Room, id string) (roomState, error) {
	t.Helper()
	out := make(chan roomState, 1)
	if err := send(t, r, Command{Kind: "getState", PlayerID: id, stateReply: out}); err != nil {
		return roomState{}, err
	}
	return <-out, nil
}

func waitFor(t *testing.T, what string, limit time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// a running room with two players in a hand; returns the id of whoever acts first (the small blind)
func startHeadsUp(t *testing.T) (r *Room, first, second string) {
	r = newRoom(1, 20, 50, 0.25, "test")
	go r.run()
	names := map[string]string{"A": "a", "B": "b"}
	for name, id := range names {
		if err := send(t, r, Command{Kind: "join", PlayerID: id, PlayerName: name, stack: 40}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range names {
		if err := send(t, r, Command{Kind: "sitIn", PlayerID: id}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "blinds", 3*time.Second, func() bool {
		s, err := state(t, r, "a")
		if err != nil || s.Hand.Pot != 0.75 || s.Hand.ActionPlayerName != s.Hand.SmallBlindName {
			return false
		}
		first = names[s.Hand.SmallBlindName]
		return first != ""
	})
	second = "a"
	if first == "a" {
		second = "b"
	}
	return r, first, second
}

func TestWinnerLeavingDuringWinMessageKeepsPot(t *testing.T) {
	useTempLedger(t)
	r, first, second := startHeadsUp(t)
	if err := send(t, r, Command{Kind: "action", PlayerID: first, ActionType: "fold"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second) // the win message is showing, the pot isn't paid yet

	if err := send(t, r, Command{Kind: "leave", PlayerID: second}); !errors.Is(err, errLeaveAfterHand) {
		t.Fatalf("leave = %v, want it delayed", err)
	}
	if err := send(t, r, Command{Kind: "sitIn", PlayerID: second}); err == nil {
		t.Error("a leaving player was able to sit back in")
	}
	waitFor(t, "winner to be removed", 8*time.Second, func() bool {
		_, err := state(t, r, second)
		return err != nil
	})
	// already correct while the other player is still seated
	wantNets(t, map[string]float64{first: -0.25, second: 0.25})

	// not in a hand, so this one leaves right away and nothing is counted twice
	if err := send(t, r, Command{Kind: "leave", PlayerID: first}); err != nil {
		t.Fatal(err)
	}
	wantNets(t, map[string]float64{first: -0.25, second: 0.25})
}

func TestLeavingAfterActingStillFolds(t *testing.T) {
	useTempLedger(t)
	r, first, second := startHeadsUp(t)
	if err := send(t, r, Command{Kind: "action", PlayerID: first, ActionType: "call"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "big blind's turn", 3*time.Second, func() bool {
		s, err := state(t, r, second)
		return err == nil && s.Hand.CurrentBet == 0.5 && s.Hand.Pot == 1
	})
	// the first player leaves when it isn't their turn
	if err := send(t, r, Command{Kind: "leave", PlayerID: first}); !errors.Is(err, errLeaveAfterHand) {
		t.Fatalf("leave = %v, want it delayed", err)
	}
	// the other player does nothing: the hand must still end, well before the 90s time limit
	waitFor(t, "hand to finish", 15*time.Second, func() bool {
		_, err := state(t, r, first)
		return err != nil
	})
	wantNets(t, map[string]float64{first: -0.5, second: 0.5})

	// the player left alone must not keep any cards
	s, err := state(t, r, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Players) != 1 || len(s.Players[0].Hand) != 0 || s.Players[0].InHand || s.Players[0].CurrentBet != 0 {
		t.Errorf("last player still has hand state: %+v", s.Players)
	}
}

func TestAllInLeaverStaysIn(t *testing.T) {
	allIn := &Player{Stack: 0, currentBet: 10}
	matched := &Player{Stack: 5, currentBet: 10}
	allIn.leaving.Store(true)
	matched.leaving.Store(true)
	h := &Hand{Players: []*Player{allIn, matched}, currentBet: 10}
	if mustFold(h, allIn) || mustFold(h, matched) {
		t.Error("a player with nothing left to decide must stay in")
	}
	h.currentBet = 15
	if !mustFold(h, matched) {
		t.Error("a player facing a bet must be folded")
	}
}

func potPlayer(id string, in float64) *Player { return &Player{ID: id, potCommitment: in} }

func TestSidePotsIncludeFoldedChips(t *testing.T) {
	folded, b, c := potPlayer("F", 5), potPlayer("B", 10), potPlayer("C", 10)
	h := &Hand{pot: 25, Players: []*Player{b, c}, dealt: []*Player{folded, b, c}}
	pots := buildSidePots(h)
	if len(pots) != 1 || pots[0].Amount != 25 || len(pots[0].eligiblePlayerIDs) != 2 {
		t.Fatalf("pots = %+v, want a single 25 pot for B and C", pots)
	}
}

func TestSidePotsAllInAndUnmatchedBet(t *testing.T) {
	// F folded after 8, C is all in for 5, B put in 10
	f, c, b := potPlayer("F", 8), potPlayer("C", 5), potPlayer("B", 10)
	h := &Hand{pot: 23, Players: []*Player{b, c}, dealt: []*Player{f, c, b}}
	pots := buildSidePots(h)
	if len(pots) != 2 || pots[0].Amount != 15 || len(pots[0].eligiblePlayerIDs) != 2 ||
		pots[1].Amount != 8 || len(pots[1].eligiblePlayerIDs) != 1 || pots[1].eligiblePlayerIDs[0] != "B" {
		t.Fatalf("pots = %+v, want 15 for both then 8 for B", pots)
	}
}

func TestSplitCentsAddsUp(t *testing.T) {
	shares := splitCents(1.00, 3)
	if shares[0] != 0.34 || shares[1] != 0.33 || shares[2] != 0.33 {
		t.Fatalf("shares = %v", shares)
	}
}

func TestShortBigBlindIsRecorded(t *testing.T) {
	p := &Player{ID: "x", Name: "X", Stack: 0.40}
	h := &Hand{Players: []*Player{p}, smallBlindSize: 0.25, pot: 0.25, currentBet: 0.25, avaliableActions: []string{"big_blind"}}
	handleAction(h, Action{PlayerID: "x", Action: "big_blind"})
	if p.potCommitment != 0.40 || p.Stack != 0 || h.currentBet != 0.40 || h.currentActionMessage != "X went all in for 0.40" {
		t.Fatalf("commitment %v stack %v bet %v message %q", p.potCommitment, p.Stack, h.currentBet, h.currentActionMessage)
	}
}
