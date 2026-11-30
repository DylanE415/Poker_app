package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTableList(t *testing.T) {
	useTempLedger(t)
	s := &Server{
		room1:    newRoom(1, 20, 50, 0.25, "small"),
		room2:    newRoom(2, 30, 100, 0.5, "big"),
		sessions: map[string]Session{"sid": {UserID: "a", ExpiresAt: time.Now().Add(time.Hour)}},
	}
	go s.room1.run()
	go s.room2.run()
	if err := send(t, s.room2, Command{Kind: "join", PlayerID: "a", PlayerName: "A", stack: 60}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/tables", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "sid"})
	res := httptest.NewRecorder()
	s.handleRoutes().ServeHTTP(res, req)

	var body struct {
		Tables []tableInfo `json:"tables"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("status %d: %v: %s", res.Code, err, res.Body)
	}
	if len(body.Tables) != 2 {
		t.Fatalf("tables = %+v", body.Tables)
	}
	one, two := body.Tables[0], body.Tables[1]
	if len(one.Players) != 0 || one.Seated || one.BigBlind != 0.5 {
		t.Errorf("table 1 = %+v", one)
	}
	if len(two.Players) != 1 || two.Players[0] != "A" || !two.Seated || two.BigBlind != 1 || two.MinBuyIn != 30 || two.MaxBuyIn != 100 {
		t.Errorf("table 2 = %+v", two)
	}

	loggedOut := httptest.NewRecorder()
	s.handleRoutes().ServeHTTP(loggedOut, httptest.NewRequest(http.MethodGet, "/tables", nil))
	if loggedOut.Code != http.StatusUnauthorized {
		t.Errorf("logged out status = %d", loggedOut.Code)
	}
}

// plays a heads up hand on the 0.50/1 table where the small blind folds
func TestBiggerTableBlindsAndWinner(t *testing.T) {
	useTempLedger(t)
	r := newRoom(2, 30, 100, 0.5, "big")
	go r.run()
	for _, id := range []string{"a", "b"} {
		if err := send(t, r, Command{Kind: "join", PlayerID: id, PlayerName: id, stack: 60}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b"} {
		if err := send(t, r, Command{Kind: "sitIn", PlayerID: id}); err != nil {
			t.Fatal(err)
		}
	}
	var s roomState
	waitFor(t, "blinds", 3*time.Second, func() bool {
		var err error
		s, err = state(t, r, "a")
		return err == nil && s.Hand.Pot == 1.5 && s.Hand.ActionPlayerName == s.Hand.SmallBlindName && s.Hand.ActionPlayerName != ""
	})
	if s.Hand.CurrentBet != 1 || s.Hand.RaiseAmount != 0.5 || len(s.Hand.Winners) != 0 {
		t.Errorf("bet %v, smallest raise %v, winners %v", s.Hand.CurrentBet, s.Hand.RaiseAmount, s.Hand.Winners)
	}
	small, big := s.Hand.SmallBlindName, s.Hand.BigBlindName
	if err := send(t, r, Command{Kind: "action", PlayerID: small, ActionType: "fold"}); err != nil {
		t.Fatal(err)
	}
	// the winner is announced while the pot is still on the table
	waitFor(t, "winner", 2*time.Second, func() bool {
		s, _ = state(t, r, "a")
		return len(s.Hand.Winners) == 1
	})
	if w := s.Hand.Winners[0]; w.Name != big || w.Amount != 1.5 {
		t.Errorf("winner = %+v, want %s winning 1.5", w, big)
	}
}
