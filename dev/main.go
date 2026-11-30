package main

import (
	"log"
	"net/http"
)

func (s *Server) handleRoutes() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("/tables", s.requireAuth(http.HandlerFunc(s.tablesHandler)))
	mux.Handle("/join", s.requireAuth(http.HandlerFunc(s.joinHandler)))
	mux.Handle("/leave", s.requireAuth(http.HandlerFunc(s.leaveHandler)))
	mux.Handle("/players", s.requireAuth(http.HandlerFunc(s.playersHandler)))
	mux.Handle("/state", s.requireAuth(http.HandlerFunc(s.getStateHandler)))
	mux.Handle("/action", s.requireAuth(http.HandlerFunc(s.setActionHandler)))
	mux.Handle("/sitInOrOut", s.requireAuth(http.HandlerFunc(s.sitInOrOutHandler)))
	mux.Handle("/emote", s.requireAuth(http.HandlerFunc(s.setEmoteHandler)))
	mux.Handle("/showHand", s.requireAuth(http.HandlerFunc(s.showHandHandler)))

	///the static pages
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.ServeFile(w, r, "./static/login/login.html")
		case http.MethodPost:
			s.loginHandler(w, r)
		default:
			http.Error(w, "use GET or POST", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/signup", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.ServeFile(w, r, "./static/signup/signup.html")
		case http.MethodPost:
			s.signupHandler(w, r)
		default:
			http.Error(w, "use GET or POST", http.StatusMethodNotAllowed)
		}
	})

	mux.Handle("/play", s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "use GET", http.StatusMethodNotAllowed)
			return
		}
		http.ServeFile(w, r, "./static/play/play.html")
	})))

	mux.Handle("/ledger", s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "use GET", http.StatusMethodNotAllowed)
			return
		}
		http.ServeFile(w, r, "./static/ledger/ledger.html")
	})))

	//for any URL starting with /static/, strip that prefix and serve the remaining path from the local ./static/ folder
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static/"))))

	// redirect to login
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})

	return mux
}

/* === main === */
func main() {
	// load users
	usersPath := "users/users.json"
	uByName, uByID, err := loadUsersJSON(usersPath)
	if err != nil {
		log.Println("users/users.json not found, trying ../users/users.json")
		usersPath = "../users/users.json"
		uByName, uByID, err = loadUsersJSON(usersPath)
		if err != nil {
			log.Fatal(err)
		}
	}

	s := &Server{
		room1:           newRoom(1, 20.0, 50.0, 0.25, "0.25/0.50 NL Hold'em"),
		room2:           newRoom(2, 30.0, 100.0, 0.5, "0.50/1 NL Hold'em"),
		usersByUsername: uByName,
		usersByID:       uByID, // <-- you use this in handlers; make sure it’s populated
		usersPath:       usersPath,
		sessions:        make(map[string]Session),
		loginAttempts:   make(map[string]loginState),
	}
	s.initSessions()

	go s.room1.run()
	go s.room2.run()

	// Same-origin setup: you can serve without CORS.
	// If you *must* keep CORS, see the note below.
	log.Println("Server on :8080")
	log.Fatal(http.ListenAndServe(":8080", s.handleRoutes()))

}
