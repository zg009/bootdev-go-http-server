package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/zg009/chirpy/internal/auth"
	"github.com/zg009/chirpy/internal/database"
)

type apiConfig struct {
	secret         string
	dbQueries      *database.Queries
	fileserverHits atomic.Int32
	platform       string
	polkaKey       string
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

func (cfg *apiConfig) CreateChirp() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		type parameters struct {
			Body string `json:"body"`
		}
		defer r.Body.Close()

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		userId, err := auth.ValidateJWT(token, cfg.secret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		decoder := json.NewDecoder(r.Body)
		params := parameters{}
		err = decoder.Decode(&params)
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

		chirp, err := cfg.dbQueries.CreateChirp(r.Context(), database.CreateChirpParams{Body: newStr, UserID: userId})
		if err != nil {
			respondWithError(w, 500, "could not create chirp")
			return
		}

		type responseStruct struct {
			Id        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Body      string `json:"body"`
			UserId    string `json:"user_id"`
		}

		resp := responseStruct{
			Id:        chirp.ID.String(),
			CreatedAt: chirp.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: chirp.UpdatedAt.UTC().Format(time.RFC3339),
			Body:      chirp.Body,
			UserId:    chirp.UserID.String(),
		}

		data, err := json.Marshal(&resp)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Something went wrong")
			return
		}

		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write(data)
	}
}

func (cfg *apiConfig) CreateUser() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		type User struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		defer r.Body.Close()

		var user User
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&user)
		if err != nil {
			respondWithError(w, 500, "could not decode request body")
			return
		}

		hashedPassword, err := auth.HashPassword(user.Password)
		if err != nil {
			respondWithError(w, 500, "failed to hash provided password")
			return
		}
		dbUser, err := cfg.dbQueries.CreateUser(r.Context(), database.CreateUserParams{
			Email:          user.Email,
			HashedPassword: hashedPassword,
		})
		if err != nil {
			respondWithError(w, 500, "could not create user")
			return
		}

		type responseUser struct {
			Id          string `json:"id"`
			CreatedAt   string `json:"created_at"`
			UpdatedAt   string `json:"updated_at"`
			Email       string `json:"email"`
			IsChirpyRed bool   `json:"is_chirpy_red"`
		}

		resp := responseUser{
			Id:          dbUser.ID.String(),
			CreatedAt:   dbUser.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:   dbUser.UpdatedAt.UTC().Format(time.RFC3339),
			Email:       dbUser.Email,
			IsChirpyRed: dbUser.IsChirpyRed,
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

func (cfg *apiConfig) getChirp() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		chirpId := r.PathValue("chirpID")
		if chirpId == "" {
			respondWithError(w, 404, "path for chirp not found")
			return
		}

		chirpUuid, err := uuid.Parse(chirpId)
		if err != nil {
			respondWithError(w, 500, "could not parse id to uuid")
			return
		}
		chirp, err := cfg.dbQueries.GetChirp(r.Context(), chirpUuid)
		if err != nil {
			respondWithError(w, 404, "could not locate chirp with id")
			return
		}
		type Chirp struct {
			Id        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Body      string `json:"body"`
			UserId    string `json:"user_id"`
		}
		responseChirp := Chirp{
			Id:        chirp.ID.String(),
			CreatedAt: chirp.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: chirp.UpdatedAt.UTC().Format(time.RFC3339),
			Body:      chirp.Body,
			UserId:    chirp.UserID.String(),
		}
		data, err := json.Marshal(responseChirp)
		if err != nil {
			respondWithError(w, 500, "could not cast chirp to json")
			return
		}
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	}
}

func (cfg *apiConfig) GetAllChirps() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		authorId := r.URL.Query().Get("author_id")

		var err error
		var chirps []database.Chirp
		if authorId == "" {
			chirps, err = cfg.dbQueries.GetAllChirps(r.Context())
			if err != nil {
				respondWithError(w, 500, "could not fetch all chirps")
				return
			}
		} else {
			authorUuid, err := uuid.Parse(authorId)
			if err != nil {
				respondWithError(w, 404, err.Error())
				return
			}
			chirps, err = cfg.dbQueries.GetAllChirpsByAuthor(r.Context(), authorUuid)
			if err != nil {
				respondWithError(w, 500, "could not fetch all chirps")
				return
			}
		}

		order := r.URL.Query().Get("sort")

		// sortedSlices := make([]database.Chirp, 0, len(chirps))
		if order == "desc" {
			sort.Slice(chirps, func(i, j int) bool {
				return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
			})
		} else {
			sort.Slice(chirps, func(i, j int) bool { return chirps[j].CreatedAt.After(chirps[i].CreatedAt) })
		}

		type Chirp struct {
			Id        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Body      string `json:"body"`
			UserId    string `json:"user_id"`
		}

		responseChirps := make([]Chirp, 0, len(chirps))

		for _, chirp := range chirps {
			responseChirps = append(responseChirps, Chirp{
				Id:        chirp.ID.String(),
				CreatedAt: chirp.CreatedAt.UTC().Format(time.RFC3339),
				UpdatedAt: chirp.UpdatedAt.UTC().Format(time.RFC3339),
				Body:      chirp.Body,
				UserId:    chirp.UserID.String(),
			})
		}

		data, err := json.Marshal(responseChirps)
		if err != nil {
			respondWithError(w, 500, "failed to convert chirps to json internally")
			return
		}
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	}
}

func (cfg *apiConfig) Login() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		type User struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		defer r.Body.Close()

		var user User
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&user)
		if err != nil {
			respondWithError(w, 500, "could not decode request body")
			return
		}

		dbUser, err := cfg.dbQueries.GetUserByEmail(r.Context(), user.Email)
		if err != nil {
			respondWithError(w, 401, "Incorrect email or password")
			return
		}

		validate, err := auth.CheckPasswordHash(user.Password, dbUser.HashedPassword)
		if !validate || err != nil {
			respondWithError(w, 401, "Incorrect email or password")
			return
		}

		token, err := auth.MakeJWT(dbUser.ID, cfg.secret, time.Second*time.Duration(3600))

		if err != nil {
			respondWithError(w, 500, "failed to create auth token")
			return
		}

		refreshToken, err := cfg.dbQueries.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
			Token:     auth.MakeRefreshToken(),
			ExpiresAt: time.Now().AddDate(0, 0, 60),
			UserID:    dbUser.ID,
		})
		if err != nil {
			respondWithError(w, 500, "failed to create refresh token")
			return
		}

		type responseUser struct {
			Id           string `json:"id"`
			CreatedAt    string `json:"created_at"`
			UpdatedAt    string `json:"updated_at"`
			Email        string `json:"email"`
			Token        string `json:"token"`
			RefreshToken string `json:"refresh_token"`
			IsChirpyRed  bool   `json:"is_chirpy_red"`
		}

		resp := responseUser{
			Id:           dbUser.ID.String(),
			CreatedAt:    dbUser.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:    dbUser.UpdatedAt.UTC().Format(time.RFC3339),
			Email:        dbUser.Email,
			Token:        token,
			RefreshToken: refreshToken.Token,
			IsChirpyRed:  dbUser.IsChirpyRed,
		}

		data, err := json.Marshal(&resp)
		if err != nil {
			respondWithError(w, 500, "could not marshal user type")
			return
		}

		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	}
}

func (cfg *apiConfig) Refresh() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		dbRefreshToken, err := cfg.dbQueries.GetRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}
		var dbRefreshTokenRevocationTime *time.Time
		if dbRefreshToken.RevokedAt.Valid {
			dbRefreshTokenRevocationTime = &dbRefreshToken.RevokedAt.Time
		} else {
			dbRefreshTokenRevocationTime = nil
		}

		if dbRefreshToken.ExpiresAt.Before(time.Now()) ||
			(dbRefreshTokenRevocationTime != nil && dbRefreshTokenRevocationTime.Before(time.Now())) {
			respondWithError(w, http.StatusUnauthorized, "refresh token expired")
			return
		}
		userId := dbRefreshToken.UserID
		newAccessToken, err := auth.MakeJWT(userId, cfg.secret, time.Duration(3600*time.Second))
		if err != nil {
			respondWithError(w, 500, "failed to generate new access token")
			return
		}

		type jsonResponse struct {
			Token string `json:"token"`
		}

		res := jsonResponse{
			Token: newAccessToken,
		}

		dat, err := json.Marshal(&res)
		if err != nil {
			respondWithError(w, 500, err.Error())
			return
		}

		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(dat)
	}
}

func (cfg *apiConfig) Revoke() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		err = cfg.dbQueries.RevokeRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, 500, err.Error())
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func (cfg *apiConfig) UpdateUser() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		type User struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		defer r.Body.Close()

		authToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		userID, err := auth.ValidateJWT(authToken, cfg.secret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		var user User
		decoder := json.NewDecoder(r.Body)
		err = decoder.Decode(&user)
		if err != nil {
			respondWithError(w, 500, "could not decode request body")
			return
		}

		newPw, err := auth.HashPassword(user.Password)
		if err != nil {
			respondWithError(w, 500, "failed to update credentials")
			return
		}

		dbUser, err := cfg.dbQueries.UpdateUser(r.Context(), database.UpdateUserParams{
			ID:             userID,
			Email:          user.Email,
			HashedPassword: newPw,
		})

		if err != nil {
			respondWithError(w, 500, "failed to update user")
			return
		}

		token, err := auth.MakeJWT(dbUser.ID, cfg.secret, time.Second*time.Duration(3600))

		if err != nil {
			respondWithError(w, 500, "failed to create auth token")
			return
		}

		refreshToken, err := cfg.dbQueries.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
			Token:     auth.MakeRefreshToken(),
			ExpiresAt: time.Now().AddDate(0, 0, 60),
			UserID:    dbUser.ID,
		})
		if err != nil {
			respondWithError(w, 500, "failed to create refresh token")
			return
		}

		type responseUser struct {
			Id           string `json:"id"`
			CreatedAt    string `json:"created_at"`
			UpdatedAt    string `json:"updated_at"`
			Email        string `json:"email"`
			Token        string `json:"token"`
			RefreshToken string `json:"refresh_token"`
			IsChirpyRed  bool   `json:"is_chirpy_red"`
		}

		resp := responseUser{
			Id:           dbUser.ID.String(),
			CreatedAt:    dbUser.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:    dbUser.UpdatedAt.UTC().Format(time.RFC3339),
			Email:        dbUser.Email,
			Token:        token,
			RefreshToken: refreshToken.Token,
			IsChirpyRed:  dbUser.IsChirpyRed,
		}

		data, err := json.Marshal(&resp)
		if err != nil {
			respondWithError(w, 500, "could not marshal user type")
			return
		}

		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	}
}

func (cfg *apiConfig) DeleteChirp() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		authToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		userID, err := auth.ValidateJWT(authToken, cfg.secret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, err.Error())
			return
		}

		chirpId := r.PathValue("chirpID")
		if chirpId == "" {
			respondWithError(w, 404, "path for chirp not found")
			return
		}

		chirpUuid, err := uuid.Parse(chirpId)
		if err != nil {
			respondWithError(w, 500, "could not parse id to uuid")
			return
		}

		chirp, err := cfg.dbQueries.GetChirp(r.Context(), chirpUuid)
		if err != nil {
			respondWithError(w, 404, "could not locate chirp with id")
			return
		}

		if chirp.UserID != userID {
			respondWithError(w, 403, "you do not have permissions to delete this chirp!")
			return
		}

		err = cfg.dbQueries.DeleteChirp(r.Context(), chirp.ID)
		if err != nil {
			respondWithError(w, 500, err.Error())
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func (cfg *apiConfig) UpgradeChirpy() func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		polkaKey, err := auth.GetApiKey(r.Header)
		if err != nil {
			respondWithError(w, 401, err.Error())
			return
		}

		if polkaKey != cfg.polkaKey {
			respondWithError(w, 401, "denied")
			return
		}

		type PolkaData struct {
			UserID uuid.UUID `json:"user_id"`
		}

		type PolkaEvent struct {
			Event string    `json:"event"`
			Data  PolkaData `json:"data"`
		}

		var event PolkaEvent
		decoder := json.NewDecoder(r.Body)
		err = decoder.Decode(&event)
		if err != nil {
			respondWithError(w, 500, "could not decode request body")
			return
		}
		// fmt.Printf("%q", event.Event)
		if event.Event != "user.upgraded" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// fmt.Printf("%q", event.Data.UserID)
		err = cfg.dbQueries.ChangeChirpyRedStatus(r.Context(), database.ChangeChirpyRedStatusParams{
			ID:          event.Data.UserID,
			IsChirpyRed: true,
		})

		if err != nil {
			respondWithError(w, http.StatusNotFound, err.Error())
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	platform := os.Getenv("PLATFORM")
	secret := os.Getenv("SERVER_SECRET")
	polkaKey := os.Getenv("POLKA_KEY")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("failed to open db with err: %v\n", err)
	}

	dbQueries := database.New(db)

	apiCfg := apiConfig{
		dbQueries: dbQueries,
		platform:  platform,
		secret:    secret,
		polkaKey:  polkaKey,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.UpgradeChirpy())

	mux.HandleFunc("PUT /api/users", apiCfg.UpdateUser())
	mux.HandleFunc("POST /api/users", apiCfg.CreateUser())

	mux.HandleFunc("POST /api/revoke", apiCfg.Revoke())
	mux.HandleFunc("POST /api/refresh", apiCfg.Refresh())
	mux.HandleFunc("POST /api/login", apiCfg.Login())

	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.getChirp())
	mux.HandleFunc("GET /api/chirps", apiCfg.GetAllChirps())
	mux.HandleFunc("POST /api/chirps", apiCfg.CreateChirp())
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.DeleteChirp())

	mux.HandleFunc("GET /admin/metrics", apiCfg.middlewareMetricsGet())
	mux.HandleFunc("POST /admin/reset", apiCfg.middlewareReset())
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
