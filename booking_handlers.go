package main

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/bookings", http.StatusFound)
}

// SessionVM is a flattened, display-ready view of a UserSession.
type SessionVM struct {
	Chain        string
	ClassID      string
	ActivityName string
	StartTime    time.Time
	EndTime      time.Time
	Studio       string
	Status       string // Norwegian display string
	StatusClass  string // Tailwind CSS classes for the badge
}

// DayGroup groups sessions under a Norwegian day label.
type DayGroup struct {
	Label    string
	Sessions []SessionVM
}

// BookingData is the template data for the bookings page and fragment.
type BookingData struct {
	Days  []DayGroup
	Error string
}

func (a *App) handleBookings(w http.ResponseWriter, r *http.Request) {
	token, ok := a.getAccessToken(w, r)
	if !ok {
		redirectToLogin(w, r)
		return
	}

	data := a.buildBookingData(token)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, "bookings.html", data); err != nil {
		http.Error(w, "Mal-feil", http.StatusInternalServerError)
	}
}

func (a *App) handleCancel(w http.ResponseWriter, r *http.Request) {
	token, ok := a.getAccessToken(w, r)
	if !ok {
		redirectToLogin(w, r)
		return
	}

	chain := r.PathValue("chain")
	classID := r.PathValue("classId")

	var cancelErr string
	if err := a.api.CancelBooking(token, chain, classID); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			clearCookie(w, cookieAccess, "/", a.cfg.Secure)
			clearCookie(w, cookieRefresh, "/", a.cfg.Secure)
			redirectToLogin(w, r)
			return
		}
		cancelErr = "Kunne ikke avbestille timen. Prøv igjen."
	}

	data := a.buildBookingData(token)
	if cancelErr != "" {
		data.Error = cancelErr
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, "bookings_list", data); err != nil {
		http.Error(w, "Mal-feil", http.StatusInternalServerError)
	}
}

func (a *App) buildBookingData(token string) BookingData {
	sessions, err := a.api.GetUserSessions(token)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return BookingData{Error: "Ikke autorisert"}
		}
		return BookingData{Error: "Kunne ikke hente timer"}
	}

	var vms []SessionVM
	for _, s := range sessions {
		if s.Status != "BOOKED" && s.Status != "WAITLIST" {
			continue
		}
		vms = append(vms, toSessionVM(s, a.loc))
	}

	return BookingData{Days: groupByDay(vms, a.loc)}
}

func toSessionVM(s UserSession, loc *time.Location) SessionVM {
	status := "Ukjent"
	statusClass := "bg-gray-500/20 text-gray-400"

	switch s.Status {
	case "BOOKED":
		status = "Booket"
		statusClass = "bg-green-500/20 text-green-400"
	case "WAITLIST":
		if s.Position != nil {
			status = fmt.Sprintf("Venteliste #%d", *s.Position)
		} else {
			status = "Venteliste"
		}
		statusClass = "bg-yellow-500/20 text-yellow-400"
	}

	return SessionVM{
		Chain:        s.Chain,
		ClassID:      s.ClassData.ID,
		ActivityName: s.ClassData.Activity.Name,
		StartTime:    s.ClassData.StartTime.In(loc),
		EndTime:      s.ClassData.EndTime.In(loc),
		Studio:       s.ClassData.Location.Studio,
		Status:       status,
		StatusClass:  statusClass,
	}
}

func groupByDay(sessions []SessionVM, loc *time.Location) []DayGroup {
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartTime.Before(sessions[j].StartTime)
	})

	var groups []DayGroup
	var currentLabel string

	for _, s := range sessions {
		label := formatDay(s.StartTime.In(loc))
		if label != currentLabel {
			groups = append(groups, DayGroup{Label: label})
			currentLabel = label
		}
		groups[len(groups)-1].Sessions = append(groups[len(groups)-1].Sessions, s)
	}

	return groups
}

var norWeekdays = [7]string{
	"Søndag", "Mandag", "Tirsdag", "Onsdag", "Torsdag", "Fredag", "Lørdag",
}

var norMonths = [13]string{
	"", "januar", "februar", "mars", "april", "mai", "juni",
	"juli", "august", "september", "oktober", "november", "desember",
}

func formatDay(t time.Time) string {
	return fmt.Sprintf("%s %d. %s", norWeekdays[t.Weekday()], t.Day(), norMonths[t.Month()])
}
