package main

// This file lists the tables for the table picker.

import (
	"encoding/json"
	"net/http"
	"time"
)

type tableInfo struct {
	ID         int      `json:"id"`
	Name       string   `json:"name"`
	SmallBlind float64  `json:"smallBlind"`
	BigBlind   float64  `json:"bigBlind"`
	MinBuyIn   float64  `json:"minBuyIn"`
	MaxBuyIn   float64  `json:"maxBuyIn"`
	MaxPlayers int      `json:"maxPlayers"`
	Players    []string `json:"players"`
	Seated     bool     `json:"seated"` // whether the person asking is at this table
}

// GET /tables
func (s *Server) tablesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	uid, ok := s.userIDFromRequest(r)
	if !ok {
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}

	tables := []tableInfo{}
	for _, room := range []*Room{s.room1, s.room2} {
		// ask the room goroutine, since it owns the player list
		stateReply := make(chan roomState, 1)
		room.commandChan <- Command{Kind: "getPlayers", stateReply: stateReply}

		select {
		case state := <-stateReply:
			// these room settings never change, so they're safe to read here
			info := tableInfo{
				ID:         room.id,
				Name:       room.RoomName,
				SmallBlind: room.smallBlindSize,
				BigBlind:   room.smallBlindSize * 2,
				MinBuyIn:   room.minStack,
				MaxBuyIn:   room.maxStack,
				MaxPlayers: maxPlayers,
				Players:    []string{},
			}
			for _, p := range state.Players {
				info.Players = append(info.Players, p.Name)
				if p.ID == uid {
					info.Seated = true
				}
			}
			tables = append(tables, info)
		case <-time.After(2 * time.Second):
			http.Error(w, "timeout waiting for tables", http.StatusGatewayTimeout)
			return
		case <-r.Context().Done():
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"tables": tables})
}
