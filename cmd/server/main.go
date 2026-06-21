package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"oncallscheduler/internal/scheduler"
)

type app struct {
	templates    *template.Template
	nextDoctorID atomic.Int64
}

type pageData struct {
	Today            string
	DefaultEnd       string
	DefaultShiftDays int
	InitialDoctorID  int
}

type doctorFormData struct {
	ID int
}

type unavailableFormData struct {
	DoctorID int
}

type resultData struct {
	Result scheduler.Result
	Error  string
}

func main() {
	funcs := template.FuncMap{
		"formatDate":      scheduler.FormatDate,
		"dictDoctor":      func(id int) doctorFormData { return doctorFormData{ID: id} },
		"dictUnavailable": func(doctorID int) unavailableFormData { return unavailableFormData{DoctorID: doctorID} },
	}
	templates := template.Must(template.New("").Funcs(funcs).ParseGlob("web/templates/*.html"))

	application := &app{templates: templates}
	application.nextDoctorID.Store(1)

	mux := http.NewServeMux()
	mux.HandleFunc("/", application.redirectHome)
	mux.HandleFunc("/index", application.index)
	mux.HandleFunc("/healthz", application.healthz)
	mux.HandleFunc("/doctors/new", application.addDoctor)
	mux.HandleFunc("/doctors/", application.doctorAction)
	mux.HandleFunc("/schedule", application.schedule)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("on-call scheduler listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

func (a *app) redirectHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/index", http.StatusSeeOther)
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	today := time.Now().Format(scheduler.DateLayout)
	defaultEnd := time.Now().AddDate(1, 0, -1).Format(scheduler.DateLayout)
	if err := a.templates.ExecuteTemplate(w, "index.html", pageData{
		Today:            today,
		DefaultEnd:       defaultEnd,
		DefaultShiftDays: 7,
		InitialDoctorID:  1,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (a *app) healthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (a *app) addDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := int(a.nextDoctorID.Add(1))
	if err := a.templates.ExecuteTemplate(w, "doctor.html", doctorFormData{ID: id}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (a *app) doctorAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/doctors/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 3 || parts[1] != "unavailability" || parts[2] != "new" {
		http.NotFound(w, r)
		return
	}

	id, err := strconv.Atoi(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := a.templates.ExecuteTemplate(w, "unavailability.html", unavailableFormData{DoctorID: id}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (a *app) schedule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		renderResultError(a, w, "Could not read the submitted form.")
		return
	}

	req, err := scheduler.ParseForm(r.PostForm)
	if err != nil {
		renderResultError(a, w, err.Error())
		return
	}

	result, err := scheduler.Generate(req)
	if err != nil {
		renderResultError(a, w, err.Error())
		return
	}

	if err := a.templates.ExecuteTemplate(w, "results.html", resultData{Result: result}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func renderResultError(a *app, w http.ResponseWriter, message string) {
	if err := a.templates.ExecuteTemplate(w, "results.html", resultData{Error: message}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
