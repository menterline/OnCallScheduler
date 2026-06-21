package scheduler

import (
	"errors"
	"fmt"
	"math/rand"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DateLayout = "2006-01-02"

type DateRange struct {
	Start time.Time
	End   time.Time
}

type Doctor struct {
	ID          int
	Name        string
	Unavailable []DateRange
}

type Request struct {
	StartDate       time.Time
	EndDate         time.Time
	ShiftLengthDays int
	Doctors         []Doctor
}

type Shift struct {
	Start time.Time
	End   time.Time
}

type Assignment struct {
	Shift  Shift
	Doctor *Doctor
	Reason string
}

type Result struct {
	Assignments []Assignment
	Warnings    []string
}

func ParseDate(value string) (time.Time, error) {
	return time.ParseInLocation(DateLayout, value, time.Local)
}

func RangesOverlap(a, b DateRange) bool {
	return !a.End.Before(b.Start) && !b.End.Before(a.Start)
}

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

func Generate(req Request) (Result, error) {
	if len(req.Doctors) == 0 {
		return Result{}, errors.New("add at least one doctor")
	}

	shifts, err := BuildShifts(req.StartDate, req.EndDate, req.ShiftLengthDays)
	if err != nil {
		return Result{}, err
	}

	best := assignDeterministic(shifts, req.Doctors)
	if isComplete(best) {
		return best, nil
	}

	random := rand.New(rand.NewSource(42))
	for i := 0; i < 200; i++ {
		candidate := assignWithRandomTies(shifts, req.Doctors, random)
		if unassignedCount(candidate) < unassignedCount(best) {
			best = candidate
		}
		if isComplete(best) {
			return best, nil
		}
	}

	return best, nil
}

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

func assignDeterministic(shifts []Shift, doctors []Doctor) Result {
	counts := make(map[int]int)
	assignments := make([]Assignment, 0, len(shifts))
	var warnings []string

	for _, shift := range shifts {
		candidates := availableDoctors(shift, doctors)
		if len(candidates) == 0 {
			reason := "No available doctor for this shift."
			assignments = append(assignments, Assignment{Shift: shift, Reason: reason})
			warnings = append(warnings, fmt.Sprintf("%s to %s is unassigned.", FormatDate(shift.Start), FormatDate(shift.End)))
			continue
		}

		sort.SliceStable(candidates, func(i, j int) bool {
			left := doctorScore(candidates[i], counts)
			right := doctorScore(candidates[j], counts)
			if left != right {
				return left < right
			}
			return strings.ToLower(candidates[i].Name) < strings.ToLower(candidates[j].Name)
		})

		chosen := candidates[0]
		counts[chosen.ID]++
		assignments = append(assignments, Assignment{Shift: shift, Doctor: &chosen})
	}

	return Result{Assignments: assignments, Warnings: warnings}
}

func assignWithRandomTies(shifts []Shift, doctors []Doctor, random *rand.Rand) Result {
	counts := make(map[int]int)
	assignments := make([]Assignment, 0, len(shifts))
	var warnings []string

	for _, shift := range shifts {
		candidates := availableDoctors(shift, doctors)
		if len(candidates) == 0 {
			reason := "No available doctor for this shift."
			assignments = append(assignments, Assignment{Shift: shift, Reason: reason})
			warnings = append(warnings, fmt.Sprintf("%s to %s is unassigned.", FormatDate(shift.Start), FormatDate(shift.End)))
			continue
		}

		bestScore := doctorScore(candidates[0], counts)
		tied := []Doctor{candidates[0]}
		for _, candidate := range candidates[1:] {
			score := doctorScore(candidate, counts)
			if score < bestScore {
				bestScore = score
				tied = []Doctor{candidate}
			} else if score == bestScore {
				tied = append(tied, candidate)
			}
		}

		chosen := tied[random.Intn(len(tied))]
		counts[chosen.ID]++
		assignments = append(assignments, Assignment{Shift: shift, Doctor: &chosen})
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

func FormatDate(t time.Time) string {
	return t.Format(DateLayout)
}
