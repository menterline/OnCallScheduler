package scheduler

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DateLayout is the canonical date format used by HTML date inputs and schedule output.
const DateLayout = "2006-01-02"

// DateRange represents an inclusive range of calendar dates.
type DateRange struct {
	Start time.Time
	End   time.Time
}

// Doctor is a schedulable clinician and the dates they cannot cover.
type Doctor struct {
	ID          int
	Name        string
	Unavailable []DateRange
}

// Request contains the complete input needed to generate a sequential schedule.
type Request struct {
	StartDate       time.Time
	EndDate         time.Time
	ShiftLengthDays int
	Doctors         []Doctor
}

// Shift is one inclusive on-call block in the generated schedule.
type Shift struct {
	Start time.Time
	End   time.Time
}

// Assignment pairs a shift with a doctor, or records why the shift was left open.
type Assignment struct {
	Shift  Shift
	Doctor *Doctor
	Reason string
}

// Result is the complete generated schedule plus user-facing warnings.
type Result struct {
	Assignments []Assignment
	Warnings    []string
}

// ParseDate parses a date in the same YYYY-MM-DD format emitted by native date inputs.
func ParseDate(value string) (time.Time, error) {
	return time.ParseInLocation(DateLayout, value, time.Local)
}

// RangesOverlap reports whether two inclusive date ranges share at least one date.
func RangesOverlap(a, b DateRange) bool {
	return !a.End.Before(b.Start) && !b.End.Before(a.Start)
}

// BuildShifts splits an inclusive schedule window into back-to-back shifts.
// The final shift is shortened when the requested date range is not evenly divisible.
func BuildShifts(start, end time.Time, shiftLengthDays int) ([]Shift, error) {
	if start.IsZero() || end.IsZero() {
		return nil, errors.New("schedule start and end dates are required")
	}
	if end.Before(start) {
		return nil, errors.New("schedule end date must be on or after the start date")
	}
	if shiftLengthDays < 1 {
		return nil, errors.New("shift length must be at least 1 day")
	}

	var shifts []Shift
	for current := start; !current.After(end); current = current.AddDate(0, 0, shiftLengthDays) {
		shiftEnd := current.AddDate(0, 0, shiftLengthDays-1)
		if shiftEnd.After(end) {
			shiftEnd = end
		}
		shifts = append(shifts, Shift{Start: current, End: shiftEnd})
	}

	return shifts, nil
}

// Generate builds the best schedule it can while treating unavailability as a hard constraint.
// It tries balanced assignments first, then backtracks into alternate choices when a path cannot
// complete. Impossible shifts remain open with warnings instead of violating availability.
func Generate(req Request) (Result, error) {
	if len(req.Doctors) == 0 {
		return Result{}, errors.New("add at least one doctor")
	}

	shifts, err := BuildShifts(req.StartDate, req.EndDate, req.ShiftLengthDays)
	if err != nil {
		return Result{}, err
	}

	return assignWithBacktracking(shifts, req.Doctors), nil
}

// ParseForm converts the HTMX schedule form into a scheduler request.
func ParseForm(values url.Values) (Request, error) {
	start, err := ParseDate(values.Get("schedule_start"))
	if err != nil {
		return Request{}, errors.New("enter a valid schedule start date")
	}
	end, err := ParseDate(values.Get("schedule_end"))
	if err != nil {
		return Request{}, errors.New("enter a valid schedule end date")
	}

	shiftLength, err := strconv.Atoi(values.Get("shift_length_days"))
	if err != nil || shiftLength < 1 {
		return Request{}, errors.New("shift length must be a positive number")
	}

	doctors, err := parseDoctors(values)
	if err != nil {
		return Request{}, err
	}

	return Request{
		StartDate:       start,
		EndDate:         end,
		ShiftLengthDays: shiftLength,
		Doctors:         doctors,
	}, nil
}

func assignWithBacktracking(shifts []Shift, doctors []Doctor) Result {
	search := backtrackingSearch{
		shifts:      shifts,
		doctors:     doctors,
		assignments: make([]Assignment, len(shifts)),
		counts:      make(map[int]int),
		bestScore:   scheduleScore{unassigned: len(shifts) + 1, spread: len(shifts) + 1, maxShifts: len(shifts) + 1},
	}
	search.run(0, 0)
	return resultWithWarnings(search.best)
}

type backtrackingSearch struct {
	shifts      []Shift
	doctors     []Doctor
	assignments []Assignment
	counts      map[int]int
	best        []Assignment
	bestScore   scheduleScore
}

type scheduleScore struct {
	unassigned int
	spread     int
	maxShifts  int
}

func (s *backtrackingSearch) run(index int, unassigned int) bool {
	if unassigned > s.bestScore.unassigned {
		return false
	}
	if index == len(s.shifts) {
		score := scoreSchedule(s.assignments, s.doctors)
		if score.betterThan(s.bestScore) {
			s.bestScore = score
			s.best = cloneAssignments(s.assignments)
		}
		return score.unassigned == 0
	}

	shift := s.shifts[index]
	candidates := availableDoctors(shift, s.doctors)
	if len(candidates) == 0 {
		s.assignments[index] = Assignment{Shift: shift, Reason: "No available doctor for this shift."}
		return s.run(index+1, unassigned+1)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		left := doctorScore(candidates[i], s.counts)
		right := doctorScore(candidates[j], s.counts)
		if left != right {
			return left < right
		}
		return strings.ToLower(candidates[i].Name) < strings.ToLower(candidates[j].Name)
	})

	for _, candidate := range candidates {
		chosen := candidate
		s.assignments[index] = Assignment{Shift: shift, Doctor: &chosen}
		s.counts[chosen.ID]++
		if s.run(index+1, unassigned) {
			return true
		}
		s.counts[chosen.ID]--
	}

	return false
}

func scoreSchedule(assignments []Assignment, doctors []Doctor) scheduleScore {
	counts := make(map[int]int)
	unassigned := 0
	for _, assignment := range assignments {
		if assignment.Doctor == nil {
			unassigned++
			continue
		}
		counts[assignment.Doctor.ID]++
	}

	minShifts := 0
	maxShifts := 0
	for i, doctor := range doctors {
		count := counts[doctor.ID]
		if i == 0 || count < minShifts {
			minShifts = count
		}
		if count > maxShifts {
			maxShifts = count
		}
	}

	return scheduleScore{
		unassigned: unassigned,
		spread:     maxShifts - minShifts,
		maxShifts:  maxShifts,
	}
}

func (s scheduleScore) betterThan(other scheduleScore) bool {
	if s.unassigned != other.unassigned {
		return s.unassigned < other.unassigned
	}
	if s.spread != other.spread {
		return s.spread < other.spread
	}
	return s.maxShifts < other.maxShifts
}

func cloneAssignments(assignments []Assignment) []Assignment {
	clone := make([]Assignment, len(assignments))
	copy(clone, assignments)
	return clone
}

func resultWithWarnings(assignments []Assignment) Result {
	var warnings []string
	for _, assignment := range assignments {
		if assignment.Doctor == nil {
			warnings = append(warnings, fmt.Sprintf("%s to %s is unassigned.", FormatDate(assignment.Shift.Start), FormatDate(assignment.Shift.End)))
		}
	}
	return Result{Assignments: assignments, Warnings: warnings}
}

func availableDoctors(shift Shift, doctors []Doctor) []Doctor {
	candidates := make([]Doctor, 0, len(doctors))
	shiftRange := DateRange{Start: shift.Start, End: shift.End}
	for _, doctor := range doctors {
		available := true
		for _, unavailable := range doctor.Unavailable {
			if RangesOverlap(shiftRange, unavailable) {
				available = false
				break
			}
		}
		if available {
			candidates = append(candidates, doctor)
		}
	}
	return candidates
}

func doctorScore(doctor Doctor, counts map[int]int) int {
	return counts[doctor.ID]
}

func isComplete(result Result) bool {
	return unassignedCount(result) == 0
}

func unassignedCount(result Result) int {
	total := 0
	for _, assignment := range result.Assignments {
		if assignment.Doctor == nil {
			total++
		}
	}
	return total
}

func parseDoctors(values url.Values) ([]Doctor, error) {
	ids := values["doctor_ids"]
	doctors := make([]Doctor, 0, len(ids))
	seen := make(map[int]bool)

	for _, rawID := range ids {
		id, err := strconv.Atoi(rawID)
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true

		name := strings.TrimSpace(values.Get(fmt.Sprintf("doctor_%d_name", id)))
		if name == "" {
			return nil, errors.New("every doctor needs a name")
		}

		unavailable, err := parseUnavailableRanges(values, id)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		doctors = append(doctors, Doctor{ID: id, Name: name, Unavailable: unavailable})
	}

	if len(doctors) == 0 {
		return nil, errors.New("add at least one doctor")
	}

	return doctors, nil
}

func parseUnavailableRanges(values url.Values, doctorID int) ([]DateRange, error) {
	starts := values[fmt.Sprintf("doctor_%d_unavailable_start", doctorID)]
	ends := values[fmt.Sprintf("doctor_%d_unavailable_end", doctorID)]
	ranges := make([]DateRange, 0, len(starts))

	for i := range starts {
		startValue := strings.TrimSpace(starts[i])
		endValue := ""
		if i < len(ends) {
			endValue = strings.TrimSpace(ends[i])
		}
		if startValue == "" && endValue == "" {
			continue
		}
		if startValue == "" || endValue == "" {
			return nil, errors.New("unavailable ranges need both a start and end date")
		}

		start, err := ParseDate(startValue)
		if err != nil {
			return nil, errors.New("enter a valid unavailable start date")
		}
		end, err := ParseDate(endValue)
		if err != nil {
			return nil, errors.New("enter a valid unavailable end date")
		}
		if end.Before(start) {
			return nil, errors.New("unavailable end date must be on or after the start date")
		}

		ranges = append(ranges, DateRange{Start: start, End: end})
	}

	return ranges, nil
}

// FormatDate formats a date for display and tests using the scheduler's canonical date layout.
func FormatDate(t time.Time) string {
	return t.Format(DateLayout)
}
