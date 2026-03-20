package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/zg009/chirpy/internal/database"
)

type apiConfig struct {
	dbQueries      *database.Queries
	fileserverHits atomic.Int32
	platform       string
}

func (a *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.fileserverHits.Add(1)
		w.Header().Add("cache-control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (a *apiConfig) middlewareReset() func(w http.ResponseWriter, r *http.Request) {
	// fmt.Printf("%v", a.platform)
	return func(w http.ResponseWriter, r *http.Request) {

		if a.platform != "dev" {
			w.WriteHeader(http.StatusForbidden)
		}
		err := a.dbQueries.DeleteAllUsers(r.Context())
		if err != nil {
			respondWithError(w, 500, "failed to delete all users")
			return
		}
		a.fileserverHits.Store(0)
		w.WriteHeader(http.StatusOK)
	}
}

func (a *apiConfig) middlewareMetricsGet() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("content-type", "text/html")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(fmt.Sprintf(`<html>
		<body>
			<h1>Welcome, Chirpy Admin</h1>
			<p>Chirpy has been visited %d times!</p>
		</body>
		</html>
		`, a.fileserverHits.Load())))
	}
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	type myError struct {
		Error string `json:"error"`
	}

	myErr := myError{
		Error: msg,
	}

	// we expect no errors here.
	dat, _ := json.Marshal(myErr)
	w.Header().Add("content-type", "application/json")
	w.WriteHeader(code)
	w.Write(dat)
}

func validateChirp(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Body string `json:"body"`
	}

	decoder := json.NewDecoder(r.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Something went wrong")
		return
	}

	if len(params.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	bodySlice := strings.Split(params.Body, " ")

	newStrSlices := make([]string, len(bodySlice))
	for _, str := range bodySlice {
		lowerStr := strings.ToLower(str)
		if lowerStr == "kerfuffle" || lowerStr == "fornax" || lowerStr == "sharbert" {
			newStrSlices = append(newStrSlices, "****")
		} else {
			newStrSlices = append(newStrSlices, str)
		}
	}
	newStr := strings.TrimSpace(strings.Join(newStrSlices, " "))

	type valid struct {
		CleanedBody string `json:"cleaned_body"`
	}

	respBody := valid{
		CleanedBody: newStr,
	}

	data, err := json.Marshal(respBody)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Something went wrong")
		return
	}

	w.Header().Set("content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (cfg *apiConfig) createUser() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		type params struct {
			Email string `json:"email"`
		}
		defer r.Body.Close()

		var email params
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&email)
		if err != nil {
			respondWithError(w, 500, "could not decode request body")
			return
		}

		user, err := cfg.dbQueries.CreateUser(r.Context(), email.Email)
		if err != nil {
			respondWithError(w, 500, "could not create user")
			return
		}

		type responseStruct struct {
			Id        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Email     string `json:"email"`
		}

		resp := responseStruct{
			Id:        user.ID.String(),
			CreatedAt: user.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: user.UpdatedAt.UTC().Format(time.RFC3339),
			Email:     user.Email,
		}

		data, err := json.Marshal(&resp)
		if err != nil {
			respondWithError(w, 500, "could not marshal user type")
			return
		}

		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write(data)
	}
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	platform := os.Getenv("PLATFORM")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("failed to open db with err: %v\n", err)
	}

	dbQueries := database.New(db)

	apiCfg := apiConfig{
		dbQueries: dbQueries,
		platform:  platform,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/users", apiCfg.createUser())
	mux.HandleFunc("GET /admin/metrics", apiCfg.middlewareMetricsGet())
	mux.HandleFunc("POST /admin/reset", apiCfg.middlewareReset())
	mux.HandleFunc("POST /api/validate_chirp", validateChirp)
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir("./")))))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("content-type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	srv := http.Server{
		Handler: mux,
		Addr:    ":8080",
	}
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		// Error starting or closing listener:
		log.Fatalf("HTTP server ListenAndServe: %v", err)
	}
}
