package main

// This file is for creating new accounts and safely reading the user maps.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	maxSignupAttempts = 3
	signupLockout     = 2 * time.Minute
)

type signupState struct {
	attempts  int
	lockUntil time.Time
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,16}$`)

var errUsernameTaken = errors.New("username taken")

// lookupUserByName finds a user by username, ignoring case.
func (s *Server) lookupUserByName(name string) (User, bool) {
	s.usersMu.RLock()
	defer s.usersMu.RUnlock()
	u, ok := s.usersByUsername[strings.ToLower(strings.TrimSpace(name))]
	return u, ok
}

func (s *Server) lookupUserByID(id string) (User, bool) {
	s.usersMu.RLock()
	defer s.usersMu.RUnlock()
	u, ok := s.usersByID[id]
	return u, ok
}

// allowSignupAttempt counts an attempt for this ip and reports whether it may proceed.
func (s *Server) allowSignupAttempt(ip string) (bool, time.Duration) {
	s.signupMu.Lock()
	defer s.signupMu.Unlock()

	if s.signupAttempts == nil {
		s.signupAttempts = make(map[string]signupState)
	}
	state := s.signupAttempts[ip]
	now := time.Now()
	if now.Before(state.lockUntil) {
		return false, time.Until(state.lockUntil)
	}
	// start counting again once an old lock has expired
	if !state.lockUntil.IsZero() {
		state = signupState{}
	}
	state.attempts++
	if state.attempts >= maxSignupAttempts {
		state.lockUntil = now.Add(signupLockout)
	}
	s.signupAttempts[ip] = state
	return true, 0
}

// POST /signup  {"username": "...", "password": "..."}
func (s *Server) signupHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()

	var req loginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}

	username := strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(username) {
		http.Error(w, "username must be 3-16 letters, numbers, _ or -", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		http.Error(w, "password is required", http.StatusBadRequest)
		return
	}
	if len(req.Password) > 72 { // bcrypt limit
		http.Error(w, "password is too long (72 characters max)", http.StatusBadRequest)
		return
	}

	// only well formed requests count towards the limit, so typos don't lock people out
	if ok, wait := s.allowSignupAttempt(s.getIpAddress(r)); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		http.Error(w, "too many signup attempts, try again in "+wait.Round(time.Second).String(), http.StatusTooManyRequests)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not hash password", http.StatusInternalServerError)
		return
	}

	u, err := s.registerUser(username, string(hash))
	if errors.Is(err, errUsernameTaken) {
		http.Error(w, "username taken", http.StatusConflict)
		return
	}
	if err != nil {
		println("signup failed:", err.Error())
		http.Error(w, "could not register user", http.StatusInternalServerError)
		return
	}
	println("created user", u.ID, u.Username)
	w.WriteHeader(http.StatusNoContent)
}

// registerUser saves a new user to users.json and adds it to the in-memory maps.
func (s *Server) registerUser(username, passwordHash string) (User, error) {
	// the lock is held for the whole check-and-save so two signups can't take the same name or id
	s.usersMu.Lock()
	defer s.usersMu.Unlock()

	key := strings.ToLower(username)
	if _, taken := s.usersByUsername[key]; taken {
		return User{}, errUsernameTaken
	}

	nextID := 1
	for id := range s.usersByID {
		if n, err := strconv.Atoi(id); err == nil && n >= nextID {
			nextID = n + 1
		}
	}
	u := User{ID: fmt.Sprintf("%02d", nextID), Username: username, PasswordHash: passwordHash}

	raw, err := os.ReadFile(s.usersPath)
	if err != nil {
		return User{}, err
	}
	// decode into maps so fields the server doesn't use (like display_name) are kept
	var file struct {
		Users []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return User{}, err
	}
	file.Users = append(file.Users, map[string]any{
		"id":            u.ID,
		"username":      u.Username,
		"password_hash": u.PasswordHash,
		"display_name":  u.Username,
	})
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return User{}, err
	}
	// write to a temp file first so a crash can't leave users.json half written
	tmp := s.usersPath + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return User{}, err
	}
	if err := os.Rename(tmp, s.usersPath); err != nil {
		return User{}, err
	}

	s.usersByUsername[key] = u
	s.usersByID[u.ID] = u
	return u, nil
}
