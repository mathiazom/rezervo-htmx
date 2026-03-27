package main

import (
	"embed"
	"html/template"
	"log"
	"net/http"
	"time"
)

//go:embed templates
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

type App struct {
	cfg  *Config
	api  *APIClient
	tmpl *template.Template
	loc  *time.Location
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	loc, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		log.Printf("warn: could not load Europe/Oslo timezone, falling back to UTC: %v", err)
		loc = time.UTC
	}

	funcMap := template.FuncMap{
		"formatTime": func(t time.Time) string {
			return t.In(loc).Format("15:04")
		},
	}

	tmpl := template.Must(
		template.New("").Funcs(funcMap).ParseFS(templateFS, "templates/*.html"),
	)

	app := &App{
		cfg:  cfg,
		api:  newAPIClient(cfg.APIURL),
		tmpl: tmpl,
		loc:  loc,
	}

	mux := http.NewServeMux()

	mux.Handle("/static/", http.FileServer(http.FS(staticFS)))

	mux.HandleFunc("GET /login", app.renderLogin)
	mux.HandleFunc("GET /auth/start", app.handleAuthStart)
	mux.HandleFunc("GET /callback", app.handleCallback)
	mux.HandleFunc("POST /logout", app.handleLogout)

	mux.HandleFunc("GET /{$}", app.handleIndex)
	mux.HandleFunc("GET /bookings", app.handleBookings)
	mux.HandleFunc("POST /cancel/{chain}/{classId}", app.handleCancel)

	log.Printf("Server starting on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
