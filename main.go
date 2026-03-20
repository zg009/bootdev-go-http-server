package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
)

type apiConfig struct {
	fileserverHits atomic.Int32
}

func (a *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.fileserverHits.Add(1)
		w.Header().Add("cache-control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (a *apiConfig) middlewareReset() func(w http.ResponseWriter, r *http.Request) {

	return func(w http.ResponseWriter, r *http.Request) {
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

func main() {
	apiCfg := apiConfig{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/metrics", apiCfg.middlewareMetricsGet())
	mux.HandleFunc("POST /admin/reset", apiCfg.middlewareReset())
	mux.HandleFunc("POST /api/validate_chirp", func(w http.ResponseWriter, r *http.Request) {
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
	})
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
