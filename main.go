package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-sqlite3"
	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB
var tpl *template.Template

type User struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Password  string    `json:"password,omitempty"`
	Points    int       `json:"points"`
	CreatedAt time.Time `json:"created_at"`
}

type Question struct {
	ID            int       `json:"id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Tags          string    `json:"tags"`
	Bounty        int       `json:"bounty"`
	AuthorID      int       `json:"author_id"`
	AuthorName    string    `json:"author_name"`
	Upvotes       int       `json:"upvotes"`
	Downvotes     int       `json:"downvotes"`
	UserVote      int       `json:"user_vote"`
	Status        string    `json:"status"`
	DisplayStatus string    `json:"display_status"`
	BestAnswer    int       `json:"best_answer"`
	AnswerCount   int       `json:"answer_count"`
	CreatedAt     time.Time `json:"created_at"`
}

type Answer struct {
	ID          int       `json:"id"`
	QuestionID  int       `json:"question_id"`
	Content     string    `json:"content"`
	AuthorID    int       `json:"author_id"`
	AuthorName  string    `json:"author_name"`
	Upvotes     int       `json:"upvotes"`
	Downvotes   int       `json:"downvotes"`
	UserVote    int       `json:"user_vote"`
	IsBest      bool      `json:"is_best"`
	CreatedAt   time.Time `json:"created_at"`
}

type VoteRequest struct {
	TargetType string `json:"target_type"`
	TargetID   int    `json:"target_id"`
	VoteType   int    `json:"vote_type"`
}

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./qa.db?_fk=1")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	initDB()
	tpl = template.Must(template.ParseGlob("static/*.html"))

	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/static/", staticHandler)
	http.HandleFunc("/api/register", registerHandler)
	http.HandleFunc("/api/login", loginHandler)
	http.HandleFunc("/api/user", userHandler)
	http.HandleFunc("/api/questions", questionsHandler)
	http.HandleFunc("/api/questions/", questionDetailHandler)
	http.HandleFunc("/api/answers", answersHandler)
	http.HandleFunc("/api/vote", voteHandler)
	http.HandleFunc("/api/accept", acceptAnswerHandler)
	http.HandleFunc("/api/search", searchHandler)
	http.HandleFunc("/api/rankings", rankingsHandler)

	fmt.Println("Server starting on :8080")
	http.ListenAndServe(":8080", nil)
}

func initDB() {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password TEXT NOT NULL,
			points INTEGER DEFAULT 100,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS questions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			tags TEXT,
			bounty INTEGER DEFAULT 0,
			author_id INTEGER NOT NULL,
			upvotes INTEGER DEFAULT 0,
			downvotes INTEGER DEFAULT 0,
			status TEXT DEFAULT 'open',
			best_answer INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (author_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS answers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			question_id INTEGER NOT NULL,
			content TEXT NOT NULL,
			author_id INTEGER NOT NULL,
			upvotes INTEGER DEFAULT 0,
			downvotes INTEGER DEFAULT 0,
			is_best INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (question_id) REFERENCES questions(id),
			FOREIGN KEY (author_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS votes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			target_type TEXT NOT NULL,
			target_id INTEGER NOT NULL,
			vote_type INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(user_id, target_type, target_id)
		)`,
		`CREATE TABLE IF NOT EXISTS point_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			points INTEGER NOT NULL,
			reason TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,

	}

	for _, stmt := range statements {
		_, err := db.Exec(stmt)
		if err != nil {
			fmt.Println("Error creating table:", err)
		}
	}
}

func staticHandler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path[len("/static/"):]
	http.ServeFile(w, r, "static/"+path)
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "static/index.html")
}

func getCurrentUser(r *http.Request) *User {
	cookie, err := r.Cookie("user_id")
	if err != nil {
		return nil
	}
	userID, _ := strconv.Atoi(cookie.Value)
	var user User
	err = db.QueryRow("SELECT id, username, points FROM users WHERE id = ?", userID).Scan(&user.ID, &user.Username, &user.Points)
	if err != nil {
		return nil
	}
	return &user
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var user User
	json.NewDecoder(r.Body).Decode(&user)

	if user.Username == "" || user.Password == "" {
		http.Error(w, "Username and password required", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO users (username, password, points) VALUES (?, ?, 100)", user.Username, user.Password)
	if err != nil {
		http.Error(w, "Username already exists", http.StatusConflict)
		return
	}

	userID, _ := result.LastInsertId()
	db.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, 100, '注册奖励')", userID)

	http.SetCookie(w, &http.Cookie{Name: "user_id", Value: fmt.Sprintf("%d", userID), Path: "/"})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"id": userID, "username": user.Username, "points": 100})
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var user User
	json.NewDecoder(r.Body).Decode(&user)

	var dbUser User
	err := db.QueryRow("SELECT id, username, password, points FROM users WHERE username = ?", user.Username).Scan(&dbUser.ID, &dbUser.Username, &dbUser.Password, &dbUser.Points)
	if err != nil || dbUser.Password != user.Password {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	http.SetCookie(w, &http.Cookie{Name: "user_id", Value: fmt.Sprintf("%d", dbUser.ID), Path: "/"})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"id": dbUser.ID, "username": dbUser.Username, "points": dbUser.Points})
}

func userHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

func questionsHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)

	if r.Method == http.MethodPost {
		if user == nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		var q Question
		json.NewDecoder(r.Body).Decode(&q)

		if q.Bounty > user.Points {
			http.Error(w, "Insufficient points", http.StatusBadRequest)
			return
		}

		tx, _ := db.Begin()
		tx.Exec("INSERT INTO questions (title, description, tags, bounty, author_id) VALUES (?, ?, ?, ?, ?)", q.Title, q.Description, q.Tags, q.Bounty, user.ID)

		if q.Bounty > 0 {
			tx.Exec("UPDATE users SET points = points - ? WHERE id = ?", q.Bounty, user.ID)
			tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, ?, '提问悬赏')", user.ID, -q.Bounty)
		}

		tx.Exec("UPDATE users SET points = points - 5 WHERE id = ?", user.ID)
		tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, -5, '发布问题')", user.ID)

		tx.Commit()

		w.WriteHeader(http.StatusCreated)
		return
	}

	rows, _ := db.Query(`
		SELECT q.id, q.title, q.description, q.tags, q.bounty, q.author_id, u.username, q.upvotes, q.downvotes, q.status, q.created_at,
		       (SELECT COUNT(*) FROM answers a WHERE a.question_id = q.id) as answer_count
		FROM questions q JOIN users u ON q.author_id = u.id
		ORDER BY q.created_at DESC LIMIT 50
	`)
	defer rows.Close()

	questions := []Question{}
	for rows.Next() {
		var q Question
		rows.Scan(&q.ID, &q.Title, &q.Description, &q.Tags, &q.Bounty, &q.AuthorID, &q.AuthorName, &q.Upvotes, &q.Downvotes, &q.Status, &q.CreatedAt, &q.AnswerCount)
		
		q.DisplayStatus = q.Status
		if q.Status == "open" && time.Since(q.CreatedAt) > 7*24*time.Hour && q.AnswerCount == 0 {
			q.DisplayStatus = "expired"
		}
		
		if user != nil {
			db.QueryRow("SELECT vote_type FROM votes WHERE user_id = ? AND target_type = 'question' AND target_id = ?", user.ID, q.ID).Scan(&q.UserVote)
		}
		questions = append(questions, q)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(questions)
}

func questionDetailHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	pathParts := strings.Split(r.URL.Path, "/")
	qID, _ := strconv.Atoi(pathParts[3])

	var q Question
	err := db.QueryRow(`
		SELECT q.id, q.title, q.description, q.tags, q.bounty, q.author_id, u.username, q.upvotes, q.downvotes, q.status, q.best_answer, q.created_at,
		       (SELECT COUNT(*) FROM answers a WHERE a.question_id = q.id) as answer_count
		FROM questions q JOIN users u ON q.author_id = u.id WHERE q.id = ?
	`, qID).Scan(&q.ID, &q.Title, &q.Description, &q.Tags, &q.Bounty, &q.AuthorID, &q.AuthorName, &q.Upvotes, &q.Downvotes, &q.Status, &q.BestAnswer, &q.CreatedAt, &q.AnswerCount)

	if err != nil {
		http.Error(w, "Question not found", http.StatusNotFound)
		return
	}

	q.DisplayStatus = q.Status
	if q.Status == "open" && time.Since(q.CreatedAt) > 7*24*time.Hour && q.AnswerCount == 0 {
		q.DisplayStatus = "expired"
	}

	if user != nil {
		db.QueryRow("SELECT vote_type FROM votes WHERE user_id = ? AND target_type = 'question' AND target_id = ?", user.ID, q.ID).Scan(&q.UserVote)
	}

	rows, _ := db.Query(`
		SELECT a.id, a.content, a.author_id, u.username, a.upvotes, a.downvotes, a.is_best, a.created_at
		FROM answers a JOIN users u ON a.author_id = u.id WHERE a.question_id = ?
		ORDER BY a.is_best DESC, a.upvotes DESC, a.created_at ASC
	`, qID)
	defer rows.Close()

	answers := []Answer{}
	for rows.Next() {
		var a Answer
		rows.Scan(&a.ID, &a.Content, &a.AuthorID, &a.AuthorName, &a.Upvotes, &a.Downvotes, &a.IsBest, &a.CreatedAt)
		if user != nil {
			db.QueryRow("SELECT vote_type FROM votes WHERE user_id = ? AND target_type = 'answer' AND target_id = ?", user.ID, a.ID).Scan(&a.UserVote)
		}
		answers = append(answers, a)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"question": q, "answers": answers})
}

func answersHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user := getCurrentUser(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var a Answer
	json.NewDecoder(r.Body).Decode(&a)

	tx, _ := db.Begin()
	result, _ := tx.Exec("INSERT INTO answers (question_id, content, author_id) VALUES (?, ?, ?)", a.QuestionID, a.Content, user.ID)

	tx.Exec("UPDATE users SET points = points + 10 WHERE id = ?", user.ID)
	tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, 10, '发布回答')", user.ID)

	tx.Commit()

	answerID, _ := result.LastInsertId()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"id": answerID})
}

func isUniqueConstraintError(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		if sqliteErr.Code == sqlite3.ErrConstraint && strings.Contains(sqliteErr.Error(), "UNIQUE constraint failed") {
			return true
		}
	}
	return false
}

func voteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user := getCurrentUser(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req VoteRequest
	json.NewDecoder(r.Body).Decode(&req)

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var existingVote int
	tx.QueryRow("SELECT vote_type FROM votes WHERE user_id = ? AND target_type = ? AND target_id = ?", user.ID, req.TargetType, req.TargetID).Scan(&existingVote)

	if existingVote != 0 {
		_, err = tx.Exec("DELETE FROM votes WHERE user_id = ? AND target_type = ? AND target_id = ?", user.ID, req.TargetType, req.TargetID)
		if err != nil {
			tx.Rollback()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if req.TargetType == "question" {
			if existingVote == 1 {
				_, err = tx.Exec("UPDATE questions SET upvotes = upvotes - 1 WHERE id = ?", req.TargetID)
			} else {
				_, err = tx.Exec("UPDATE questions SET downvotes = downvotes - 1 WHERE id = ?", req.TargetID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		} else {
			if existingVote == 1 {
				_, err = tx.Exec("UPDATE answers SET upvotes = upvotes - 1 WHERE id = ?", req.TargetID)
			} else {
				_, err = tx.Exec("UPDATE answers SET downvotes = downvotes - 1 WHERE id = ?", req.TargetID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			var authorID int
			tx.QueryRow("SELECT author_id FROM answers WHERE id = ?", req.TargetID).Scan(&authorID)
			if existingVote == 1 {
				_, err = tx.Exec("UPDATE users SET points = points - 2 WHERE id = ?", authorID)
				if err != nil {
					tx.Rollback()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, -2, '取消点赞')", authorID)
			} else {
				_, err = tx.Exec("UPDATE users SET points = points + 1 WHERE id = ?", authorID)
				if err != nil {
					tx.Rollback()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, 1, '取消踩')", authorID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}

	if req.VoteType != 0 && (existingVote == 0 || existingVote != req.VoteType) {
		_, err = tx.Exec("INSERT INTO votes (user_id, target_type, target_id, vote_type) VALUES (?, ?, ?, ?)", user.ID, req.TargetType, req.TargetID, req.VoteType)
		if err != nil {
			tx.Rollback()
			if isUniqueConstraintError(err) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "already_voted"})
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if req.TargetType == "question" {
			if req.VoteType == 1 {
				_, err = tx.Exec("UPDATE questions SET upvotes = upvotes + 1 WHERE id = ?", req.TargetID)
			} else {
				_, err = tx.Exec("UPDATE questions SET downvotes = downvotes + 1 WHERE id = ?", req.TargetID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		} else {
			if req.VoteType == 1 {
				_, err = tx.Exec("UPDATE answers SET upvotes = upvotes + 1 WHERE id = ?", req.TargetID)
			} else {
				_, err = tx.Exec("UPDATE answers SET downvotes = downvotes + 1 WHERE id = ?", req.TargetID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			var authorID int
			tx.QueryRow("SELECT author_id FROM answers WHERE id = ?", req.TargetID).Scan(&authorID)
			if req.VoteType == 1 {
				_, err = tx.Exec("UPDATE users SET points = points + 2 WHERE id = ?", authorID)
				if err != nil {
					tx.Rollback()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, 2, '被点赞')", authorID)
			} else {
				_, err = tx.Exec("UPDATE users SET points = points - 1 WHERE id = ?", authorID)
				if err != nil {
					tx.Rollback()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, -1, '被踩')", authorID)
			}
			if err != nil {
				tx.Rollback()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func acceptAnswerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user := getCurrentUser(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var data struct {
		AnswerID int `json:"answer_id"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	var q Question
	db.QueryRow("SELECT id, author_id, bounty, status FROM questions q JOIN answers a ON q.id = a.question_id WHERE a.id = ?", data.AnswerID).Scan(&q.ID, &q.AuthorID, &q.Bounty, &q.Status)

	if q.AuthorID != user.ID || q.Status != "open" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	var answerAuthorID int
	db.QueryRow("SELECT author_id FROM answers WHERE id = ?", data.AnswerID).Scan(&answerAuthorID)

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = tx.Exec("UPDATE questions SET status = 'closed', best_answer = ? WHERE id = ?", data.AnswerID, q.ID)
	if err != nil {
		tx.Rollback()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = tx.Exec("UPDATE answers SET is_best = 1 WHERE id = ?", data.AnswerID)
	if err != nil {
		tx.Rollback()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = tx.Exec("UPDATE users SET points = points + 25 WHERE id = ?", answerAuthorID)
	if err != nil {
		tx.Rollback()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, 25, '回答被采纳')", answerAuthorID)
	if err != nil {
		tx.Rollback()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if q.Bounty > 0 {
		_, err = tx.Exec("UPDATE users SET points = points + ? WHERE id = ?", q.Bounty, answerAuthorID)
		if err != nil {
			tx.Rollback()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		_, err = tx.Exec("INSERT INTO point_history (user_id, points, reason) VALUES (?, ?, '获得悬赏')", answerAuthorID, q.Bounty)
		if err != nil {
			tx.Rollback()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func searchHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	query := r.URL.Query().Get("q")
	searchQuery := "%" + query + "%"

	rows, _ := db.Query(`
		SELECT q.id, q.title, q.description, q.tags, q.bounty, q.author_id, u.username, q.upvotes, q.downvotes, q.status, q.created_at,
		       (SELECT COUNT(*) FROM answers a WHERE a.question_id = q.id) as answer_count
		FROM questions q JOIN users u ON q.author_id = u.id
		WHERE q.title LIKE ? OR q.description LIKE ? OR q.tags LIKE ?
		ORDER BY q.created_at DESC LIMIT 50
	`, searchQuery, searchQuery, searchQuery)
	defer rows.Close()

	questions := []Question{}
	for rows.Next() {
		var q Question
		rows.Scan(&q.ID, &q.Title, &q.Description, &q.Tags, &q.Bounty, &q.AuthorID, &q.AuthorName, &q.Upvotes, &q.Downvotes, &q.Status, &q.CreatedAt, &q.AnswerCount)
		
		q.DisplayStatus = q.Status
		if q.Status == "open" && time.Since(q.CreatedAt) > 7*24*time.Hour && q.AnswerCount == 0 {
			q.DisplayStatus = "expired"
		}
		
		if user != nil {
			db.QueryRow("SELECT vote_type FROM votes WHERE user_id = ? AND target_type = 'question' AND target_id = ?", user.ID, q.ID).Scan(&q.UserVote)
		}
		questions = append(questions, q)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(questions)
}

func rankingsHandler(w http.ResponseWriter, r *http.Request) {
	rows, _ := db.Query("SELECT id, username, points FROM users ORDER BY points DESC LIMIT 20")
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		rows.Scan(&u.ID, &u.Username, &u.Points)
		users = append(users, u)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}
