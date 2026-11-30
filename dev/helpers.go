// room number reqest to int
package main

import (
	"fmt"
	"math"
	"strconv"
)

type Action struct {
	PlayerID  string  `json:"playerId"`
	Action    string  `json:"action"` // "raise", "call", "fold", "check", "clear", "emote", "small_blind", "big_blind"
	EmoteType string  `json:"emoteType"`
	Amount    float64 `json:"amount"`
}

// for rmaking the latest action the current action in the channel
func enqueueLatestAction(ch chan Action, a Action) {
	for {
		select {
		case ch <- a:
			// sent successfully; done
			return
		case <-ch:
			// channel was full; drop the value; and repeat the loop
		}
	}
}

// for clearing a channel
func drainPendingActions(ch chan Action) {

	for {
		select {
		case <-ch:

		default:
			return
		}
	}
}

func drainCallsAndRaises(ch chan Action) {
	var keep []Action

	for {
		select {
		case act, ok := <-ch:
			if !ok {
				return
			}

			if act.Action == "call" || act.Action == "raise" {
				// drop stale bet
				continue
			}

			keep = append(keep, act)

		default:
			goto RESEND
		}
	}

RESEND:
	for _, act := range keep {
		select {
		case ch <- act:
			// restored
		default:
			// channel full, skip to avoid blocking
		}
	}
}

func room_request_to_int(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("missing required room id")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid room id: %s", s)
	}
	if n != 1 && n != 2 {
		return 0, fmt.Errorf("room id must be 1 or 2")
	}
	return n, nil
}

// check if a string is in a slice
func contains(slice []string, value string) bool {
	for _, v := range slice {
		if v == value {
			return true
		}
	}
	return false
}

// get player by id from hand
func FindPlayerIndex(H *Hand, id string) int {
	for i, p := range H.Players {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// formatMoney is how amounts are written in table messages
func formatMoney(n float64) string {
	return strconv.FormatFloat(n, 'f', 2, 64)
}

// move dcimal over 2 and round
func roundToNearestCent(n float64) float64 {
	return math.Round(n*100) / 100
}
