package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// potWinner is how much of the pot a player won, so the table can show the chips going to them
type potWinner struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

type showDownHand struct {
	PlayerName string
	Hand       []Card
}
type Hand struct {
	//all pointers to players
	Room                 *Room
	Players              []*Player
	dealt                []*Player // everyone dealt in, including those who later fold
	actionPlayerIndex    int
	deck                 []Card
	currentState         string // "pre-flop", "flop", "turn", "river", "showdown"
	board                []Card
	pot                  float64
	avaliableActions     []string // "raise", "call", "fold", "check" (changes based on state)
	raiseAmount          float64
	currentBet           float64
	smallBlindIndex      int
	smallBlindSize       float64
	smallBlindName       string
	bigBlindName         string
	dealerName           string
	skipToShowdown       bool
	showDownHands        []showDownHand
	winners              []potWinner
	showDownMessage      string
	currentActionMessage string
	actionPlayerDeadline time.Time
	leaveSignal          chan struct{} // wakes the hand when a player asks to leave
	//for locking hand to prevent race conditions
	lock sync.Mutex
}

const (
	timeLimitPerAction = 30 //seconds
	actionDelayMS      = 200
)

// 7 2 off bounty
func isSevenTwoOff(player *Player) bool {
	if (player.Hand[0].Rank == "2" && player.Hand[1].Rank == "7" && (player.Hand[0].Suit != player.Hand[1].Suit)) || (player.Hand[0].Rank == "7" && player.Hand[1].Rank == "2" && (player.Hand[0].Suit != player.Hand[1].Suit)) {
		return true

	}
	return false
}
func (h *Hand) collectSevenTwoBounty(r *Room, p *Player) {
	for i := range r.players {
		if r.players[i].ID == p.ID {
			continue
		} else if r.players[i].Stack < h.smallBlindSize*2 {
			p.Stack += r.players[i].Stack
			r.players[i].Stack = 0
		} else {
			p.Stack += h.smallBlindSize * 2
			r.players[i].Stack -= h.smallBlindSize * 2
		}
	}

}

func shuffleDeck(deck []Card) {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	for i := len(deck) - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		deck[i], deck[j] = deck[j], deck[i]
	}
}

func checkPlayerCanAct(p *Player) bool {
	return p.Stack > 0 && p.canAct
}

func FindPlayerIndexInHand(H *Hand, id string) int {
	for i, p := range H.Players {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// remove player at idx and keep SB + action index sane
func removePlayerAt(h *Hand, idx int) {
	n := len(h.Players)
	if idx < 0 || idx >= n {
		return
	}

	// delete
	h.Players = append(h.Players[:idx], h.Players[idx+1:]...)
	n-- // new length

	if n == 0 {
		h.actionPlayerIndex = -1
		h.smallBlindIndex = -1
		h.smallBlindName = ""
		return
	}

	// fix small blind
	if h.smallBlindIndex == idx {
		// SB folded → seat that slid in becomes SB
		h.smallBlindIndex = idx
		if h.smallBlindIndex >= n {
			h.smallBlindIndex = 0
		}
	} else if h.smallBlindIndex > idx {
		h.smallBlindIndex--
	}

	// refresh SB name
	if h.smallBlindIndex >= 0 && h.smallBlindIndex < n {
		h.smallBlindName = h.Players[h.smallBlindIndex].Name
	}

	// if the player that folded is acting
	if h.actionPlayerIndex == idx {
		// set to the seat just before the removed one, so +1 below hits the correct next actor
		h.actionPlayerIndex = (idx - 1 + n) % n
	} else if h.actionPlayerIndex > idx {
		h.actionPlayerIndex--
	}
}

func nextEligible(H *Hand, start int) int {

	n := len(H.Players)
	for step := 0; step < n; step++ {
		i := (start + step) % n
		if checkPlayerCanAct(H.Players[i]) {
			return i
		}
	}
	return -1
}

type SidePot struct {
	eligiblePlayerIDs []string
	Amount            float64
}

// buildSidePots splits the pot into layers, one for each amount a remaining player put in.
// H.Players are the players still in the hand. H.dealt also includes those who folded,
// whose chips count towards each layer but who can't win any of them.
// A bet nobody matched ends up in a layer only the bettor can win, which returns it.
func buildSidePots(H *Hand) []SidePot {
	contributors := H.dealt
	if contributors == nil {
		contributors = H.Players
	}
	live := make([]*Player, len(H.Players))
	copy(live, H.Players)
	// ascending order(lowest to highest)
	sort.SliceStable(live, func(i, j int) bool {
		return live[i].potCommitment < live[j].potCommitment
	})

	var sidePots []SidePot
	previous := 0.0
	accounted := 0.0
	for i, p := range live {
		level := p.potCommitment
		if level <= previous {
			continue // same layer as the player before
		}
		amount := 0.0
		for _, c := range contributors {
			amount += math.Max(0, math.Min(c.potCommitment, level)-previous)
		}
		amount = roundToNearestCent(amount)

		newPot := SidePot{Amount: amount}
		for _, eligible := range live[i:] {
			newPot.eligiblePlayerIDs = append(newPot.eligiblePlayerIDs, eligible.ID)
		}
		sidePots = append(sidePots, newPot)
		accounted += amount
		previous = level
	}

	// anything left over (a folded player put in more than anyone remaining) goes in the last pot
	if left := roundToNearestCent(H.pot - accounted); left != 0 && len(sidePots) > 0 {
		last := &sidePots[len(sidePots)-1]
		last.Amount = roundToNearestCent(last.Amount + left)
	}
	return sidePots
}

// splitCents divides an amount into n shares of whole cents that add up exactly.
// Any odd cents go to the first shares.
func splitCents(amount float64, n int) []float64 {
	cents := int(math.Round(amount * 100))
	shares := make([]float64, n)
	for i := range shares {
		share := cents / n
		if i < cents%n {
			share++
		}
		shares[i] = float64(share) / 100
	}
	return shares
}

// includes reports whether the player was dealt into this hand.
// dealt never changes after newHand, so the room goroutine can safely read it.
func (h *Hand) includes(p *Player) bool {
	for _, d := range h.dealt {
		if d == p {
			return true
		}
	}
	return false
}

func shouldEndHand(H *Hand) bool {
	return len(H.Players) == 1 || H.pot == 0
}

// addWinnings adds to a player's total for this hand
func (h *Hand) addWinnings(name string, amount float64) {
	for i := range h.winners {
		if h.winners[i].Name == name {
			h.winners[i].Amount = roundToNearestCent(h.winners[i].Amount + amount)
			return
		}
	}
	h.winners = append(h.winners, potWinner{Name: name, Amount: amount})
}

// if hand ended before showdown(1 player left), award pot to winning player, send message
func endHandEarly(H *Hand) {
	winningPlayer := H.Players[0]
	bounty := isSevenTwoOff(winningPlayer)
	H.addWinnings(winningPlayer.Name, roundToNearestCent(H.pot))
	message := fmt.Sprintf("%s wins %s", winningPlayer.Name, formatMoney(H.pot))
	if bounty {
		message += " and gets 7 2 bounty"
	}
	//change state to showdown because frontend needs that to display the message
	H.currentState = "showdown"
	H.showDownMessage = message
	time.Sleep(4 * time.Second)
	if bounty {
		H.collectSevenTwoBounty(H.Room, winningPlayer)
	}
	winningPlayer.Stack += H.pot
	H.pot = 0
}

// if there are 2 or more players and they is only 1 or 0 players with anything left in stack
// we skip to showdown as they cannot act and are all in
func skipToShowdown(H *Hand) bool {
	playersCanAct := 0
	totalPlayers := len(H.Players)
	for i := range H.Players {
		if checkPlayerCanAct(H.Players[i]) {
			playersCanAct++
		}
	}
	if totalPlayers >= 2 && playersCanAct <= 1 {
		return true
	}
	return false
}

func newHand(players []*Player, smallBlindPosition int, smallBlindSize float64, r *Room) *Hand {
	suits := []string{"S", "H", "D", "C"}
	ranks := []string{"14", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13"}
	deck := make([]Card, 0, 52)

	for _, suit := range suits {
		for _, rank := range ranks {
			deck = append(deck, Card{Suit: suit, Rank: rank})
		}
	}
	shuffleDeck(deck)
	dealerName := ""
	if len(players) > 2 {
		//dealer is the player right before the small blind
		dealerName = players[((smallBlindPosition + len(players) - 1) % len(players))].Name
	}

	return &Hand{
		Players:           players,
		dealt:             append([]*Player(nil), players...), // a copy: folding edits Players in place
		actionPlayerIndex: smallBlindPosition,
		smallBlindIndex:   smallBlindPosition,
		smallBlindName:    players[smallBlindPosition].Name,
		bigBlindName:      players[(smallBlindPosition+1)%len(players)].Name,
		dealerName:        dealerName,
		deck:              deck,
		currentState:      "pre-flop",
		pot:               0,
		avaliableActions:  []string{"raise", "fold", "check", "clear"},
		smallBlindSize:    smallBlindSize,
		currentBet:        0,
		raiseAmount:       0,
		skipToShowdown:    false,
		Room:              r,
		leaveSignal:       make(chan struct{}, 1),
	}
}

// mustFold reports whether a player who has left should be folded now. Someone who is all in,
// or who has matched an all in with nobody left to bet against, stays in until showdown.
func mustFold(h *Hand, p *Player) bool {
	if !p.leaving.Load() || p.Stack <= 0 {
		return false
	}
	withChips := 0
	for _, other := range h.Players {
		if other.Stack > 0 {
			withChips++
		}
	}
	return p.currentBet < h.currentBet || withChips >= 2
}

// foldLeavers folds players who have left, without waiting for their turn
func foldLeavers(h *Hand) {
	for i := 0; i < len(h.Players) && len(h.Players) > 1; {
		p := h.Players[i]
		if !mustFold(h, p) {
			i++
			continue
		}
		wasNext := i == h.actionPlayerIndex
		if !handleAction(h, Action{PlayerID: p.ID, Action: "fold"}) {
			i++
			continue
		}
		if wasNext {
			// the player who moved into this seat is next
			h.actionPlayerIndex = i % len(h.Players)
		}
	}
}

func streetLoop(h *Hand) {
	h.actionPlayerIndex = h.smallBlindIndex
	//if pre flop small blind raises
	if h.currentState == "pre-flop" {
		h.avaliableActions = []string{"big_blind", "small_blind"}
		print("small blind is: ", h.Players[h.actionPlayerIndex].ID, "\n")
		handleAction(h, Action{PlayerID: h.Players[h.actionPlayerIndex].ID, Action: "small_blind", Amount: h.smallBlindSize})
		//big blind raise
		h.actionPlayerIndex = (h.actionPlayerIndex + 1) % len(h.Players)
		print("big blind is: ", h.Players[h.actionPlayerIndex].ID, "\n")
		handleAction(h, Action{PlayerID: h.Players[h.actionPlayerIndex].ID, Action: "big_blind", Amount: h.smallBlindSize})
		h.avaliableActions = []string{"raise", "fold", "clear", "call"}
		//blind can still act after raising
		h.actionPlayerIndex = (h.actionPlayerIndex + 1) % len(h.Players)
		for i := range h.Players {
			h.Players[i].canAct = true
		}
	}
	for {
		foldLeavers(h)

		//check if everyone called the blind, then set actions to either check/raise/fold for big blind
		if h.currentBet == (h.smallBlindSize*2) && h.bigBlindName == h.Players[h.actionPlayerIndex].Name && h.Players[h.actionPlayerIndex].currentBet == h.smallBlindSize*2 {
			h.avaliableActions = []string{"check", "raise", "fold", "clear"}
		}
		// if only one player left, street over
		if len(h.Players) == 1 {
			break
		}

		acting := nextEligible(h, h.actionPlayerIndex)
		if acting == -1 {
			break // no one else can act -> street over
		}

		h.actionPlayerIndex = acting
		cur := h.Players[acting]
		println("player:", cur.ID, "is acting")
		fmt.Printf("can do: %s\n", strings.Join(h.avaliableActions, ", "))

		// Wait on THIS player until valid action or timeout
		h.actionPlayerDeadline = time.Now().Add(timeLimitPerAction * time.Second)
		timer := time.NewTimer(time.Duration(timeLimitPerAction)*time.Second + cur.timebank)
		for {
			var act Action

			select {
			case act = <-cur.pendingAction:
				// Ignore messages not from this player or not currently allowed
				//see if player used up timebank time
				if time.Now().After(h.actionPlayerDeadline) {
					usedTime := time.Since(h.actionPlayerDeadline)
					cur.timebank -= time.Duration(usedTime)
				}
				if act.PlayerID != cur.ID || !contains(h.avaliableActions, act.Action) {
					continue
				}
				//  if valid -> stop waiting
				if handleAction(h, act) {
					if !timer.Stop() {
						<-timer.C
					}
					goto nextActor
				}
				// invalid -> keep waiting; timer continues

			case <-h.leaveSignal:
				if mustFold(h, cur) {
					handleAction(h, Action{PlayerID: cur.ID, Action: "fold"})
					timer.Stop()
					goto nextActor
				}
				foldLeavers(h)
				if len(h.Players) == 1 {
					timer.Stop() // everyone else is gone, the hand is over
					goto nextActor
				}

			case <-timer.C:
				// Timeout -> default move for THIS
				//if they are sitting out fold to timeout
				cur.timebank = 0
				if cur.sittingOut {
					handleAction(h, Action{PlayerID: cur.ID, Action: "fold"})
				}
				if contains(h.avaliableActions, "check") {
					handleAction(h, Action{PlayerID: cur.ID, Action: "check"})
				} else {
					// if they folded because of timeout make them sit out
					cur.sittingOut = true
					handleAction(h, Action{PlayerID: cur.ID, Action: "fold"})
				}
				goto nextActor

			}
		}

	nextActor:
		// Advance seat (slice may have shrunk on fold; modulo keeps us in range)
		if len(h.Players) == 0 {
			break
		}
		h.actionPlayerIndex %= len(h.Players)
		h.actionPlayerIndex = (h.actionPlayerIndex + 1) % len(h.Players)
	}
	//resert all current bets and actions
	h.avaliableActions = []string{"raise", "check", "fold", "clear"}
	h.raiseAmount = 0
	h.currentBet = 0
	for i := range h.Players {
		h.Players[i].canAct = true
		h.Players[i].currentBet = 0
		drainPendingActions(h.Players[i].pendingAction)
	}

}

func (h *Hand) run() {

	//clear player cards and amount they can win this hand
	playerCount := 0
	for i := range h.Players {
		h.Players[i].Hand = []Card{}
		h.Players[i].potCommitment = 0
		h.Players[i].folded = false
		h.Players[i].currentBet = 0
		h.Players[i].timebank = time.Second * 60
		h.Players[i].ShowCards = false
		playerCount++
		drainPendingActions(h.Players[i].pendingAction)

	}
	h.board = []Card{}
	h.pot = 0
	//deal players 2 cards, 1 card at a time
	for i := 0; i < 2; i++ {
		for j := range h.Players {
			h.Players[j].Hand = append(h.Players[j].Hand, h.deck[0])
			h.deck = h.deck[1:]
		}
	}

	println("players have cards:")
	for _, p := range h.Players {
		print(p.Name, ": ")
		for _, c := range p.Hand {
			print(c.Rank, c.Suit)
			print(", ")
		}
		println()
	}

	// ===== PRE-FLOP =====
	print("pre-flop\n")
	if h.currentState == "pre-flop" {
		streetLoop(h)
		if skipToShowdown(h) {
			h.skipToShowdown = true
			h.actionPlayerIndex = 0
		} else if shouldEndHand(h) {
			endHandEarly(h)
			return
		}
		h.currentState = "flop"
	}

	print("Pre-flop done, moving to flop\n")
	// ===== FLOP =====
	if h.currentState == "flop" {
		h.deck = h.deck[1:]                      // burn
		h.board = append(h.board, h.deck[:3]...) // flop
		h.deck = h.deck[3:]

		print("Flop: ")
		for _, c := range h.board {
			print(c.Rank, c.Suit)
			print(", ")
		}

		if !h.skipToShowdown {
			streetLoop(h)
		}

		//check if we should skip to showdown/end
		if skipToShowdown(h) {
			h.skipToShowdown = true
			h.actionPlayerIndex = 0
		} else if shouldEndHand(h) {
			endHandEarly(h)
			return
		}
		//wait 1 sec to display board
		time.Sleep(1 * time.Second)
		h.currentState = "turn"
	}

	print("Flop done, moving to turn\n")
	// ===== TURN =====
	if h.currentState == "turn" {
		h.deck = h.deck[1:]                  // burn
		h.board = append(h.board, h.deck[0]) // turn
		h.deck = h.deck[1:]

		print("Turn: ")
		for _, c := range h.board {
			print(c.Rank, c.Suit)
			print(", ")
		}
		if !h.skipToShowdown {
			streetLoop(h)
		}

		if skipToShowdown(h) {
			h.skipToShowdown = true
			h.actionPlayerIndex = 0
		} else if shouldEndHand(h) {
			endHandEarly(h)
			return
		}
		time.Sleep(1 * time.Second)
		h.currentState = "river"
	}

	print("Turn done, moving to river\n")
	// ===== RIVER =====
	if h.currentState == "river" {
		h.deck = h.deck[1:]                  // burn
		h.board = append(h.board, h.deck[0]) // river
		h.deck = h.deck[1:]

		print("River: ")
		for _, c := range h.board {
			print(c.Rank, c.Suit)
			print(", ")
		}
		if !h.skipToShowdown {
			streetLoop(h)
		}
		//no need to check for a skip to showdown since it is next street,but still check end
		if shouldEndHand(h) {
			endHandEarly(h)
			return
		}

		time.Sleep(1 * time.Second)

	}

	print("River done, moving to showdown\n")
	h.currentState = "showdown"

	// showdown

	//make all side pots
	SidePots := buildSidePots(h)
	//get all players best hands
	showdownhands := make([]showDownHand, len(h.Players))
	playerHands := make([]playerHand, len(h.Players))
	for i := range h.Players {
		playerHands[i] = playerHand{playerId: h.Players[i].ID, hand: getPlayerBestHand(h, h.Players[i])}
		showdownhands[i] = showDownHand{PlayerName: h.Players[i].Name, Hand: h.Players[i].Hand}

	}

	//for each side pot
	showdownmessage := ""
	bountyCollected := false
	for i, currentPot := range SidePots {
		// only the players who put enough in can win this pot
		eligibleHands := make([]playerHand, 0, len(playerHands))
		for _, ph := range playerHands {
			if contains(currentPot.eligiblePlayerIDs, ph.playerId) {
				eligibleHands = append(eligibleHands, ph)
			}
		}
		winningHands := getShowdownBestHand(eligibleHands)
		if len(winningHands) == 0 {
			continue
		}
		print("pot ", i+1, " is:", currentPot.Amount, "\n")
		if i == 0 && len(winningHands) > 1 {
			showdownmessage += "chopping with " + strconv.Itoa(len(winningHands)) + " players \n"
		}

		// split in whole cents so no money is created or lost
		shares := splitCents(currentPot.Amount, len(winningHands))
		for w, winning := range winningHands {
			winner := h.Players[FindPlayerIndex(h, winning.playerId)]
			winner.Stack = roundToNearestCent(winner.Stack + shares[w])
			if len(currentPot.eligiblePlayerIDs) > 1 || len(h.Players) == 1 {
				h.addWinnings(winner.Name, shares[w])
			}
			h.pot -= shares[w]
			println(winner.Name, "wins", formatMoney(shares[w]), "with", string(winning.hand.Type))
			if i == 0 {
				if w > 0 {
					showdownmessage += "\n"
				}
				showdownmessage += winner.Name + " wins " + formatMoney(shares[w]) + " with " + string(winning.hand.Type)
			}
		}

		// the bounty is paid once, for winning a contested pot outright (not for getting back an unmatched bet)
		if !bountyCollected && len(winningHands) == 1 && len(currentPot.eligiblePlayerIDs) > 1 {
			winner := h.Players[FindPlayerIndex(h, winningHands[0].playerId)]
			if isSevenTwoOff(winner) {
				h.collectSevenTwoBounty(h.Room, winner)
				bountyCollected = true
				showdownmessage += "\n" + winner.Name + " collected 7 2 bounty"
			}
		}
	}
	h.pot = roundToNearestCent(h.pot) // clear floating point leftovers

	//if only 1 player dont show hand unless it is 7 2 off
	if len(showdownhands) <= 1 {
		if ((showdownhands[0].Hand[0].Rank == "7" && showdownhands[0].Hand[1].Rank == "2") && showdownhands[0].Hand[0].Suit != showdownhands[0].Hand[1].Suit) || ((showdownhands[0].Hand[1].Rank == "7" && showdownhands[0].Hand[0].Rank == "2") && showdownhands[0].Hand[0].Suit != showdownhands[0].Hand[1].Suit) {
		} else {
			showdownmessage = showdownhands[0].PlayerName + " wins"
			showdownhands = nil
		}
	}

	h.currentActionMessage = ""
	h.showDownHands = showdownhands
	h.showDownMessage = showdownmessage
	time.Sleep(7 * time.Second)
	h.showDownMessage = ""

	//make all players with 0 stack sitting out
	for i := range h.Players {
		if h.Players[i].Stack <= 0 {
			h.Players[i].sittingOut = true
		}
	}

}
