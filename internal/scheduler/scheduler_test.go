package scheduler

import (
	"net/url"
	"testing"
)

func mustDate(t *testing.T, value string) string {
	t.Helper()
	parsed, err := ParseDate(value)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", value, err)
	}
	return parsed.Format(DateLayout)
}

func TestRangesOverlap(t *testing.T) {
	aStart, _ := ParseDate("2026-01-01")
	aEnd, _ := ParseDate("2026-01-07")
	bStart, _ := ParseDate("2026-01-07")
	bEnd, _ := ParseDate("2026-01-10")
	cStart, _ := ParseDate("2026-01-08")
	cEnd, _ := ParseDate("2026-01-10")

	if !RangesOverlap(DateRange{Start: aStart, End: aEnd}, DateRange{Start: bStart, End: bEnd}) {
		t.Fatal("expected inclusive boundary overlap")
	}
	if RangesOverlap(DateRange{Start: aStart, End: aEnd}, DateRange{Start: cStart, End: cEnd}) {
		t.Fatal("did not expect separated ranges to overlap")
	}
}

func TestBuildShiftsSplitsSequentialBlocks(t *testing.T) {
	start, _ := ParseDate("2026-01-01")
	end, _ := ParseDate("2026-01-10")

	shifts, err := BuildShifts(start, end, 3)
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		start string
		end   string
	}{
		{"2026-01-01", "2026-01-03"},
		{"2026-01-04", "2026-01-06"},
		{"2026-01-07", "2026-01-09"},
		{"2026-01-10", "2026-01-10"},
	}

	if len(shifts) != len(want) {
		t.Fatalf("len(shifts) = %d, want %d", len(shifts), len(want))
	}
	for i, shift := range shifts {
		if FormatDate(shift.Start) != want[i].start || FormatDate(shift.End) != want[i].end {
			t.Fatalf("shift %d = %s/%s, want %s/%s", i, FormatDate(shift.Start), FormatDate(shift.End), want[i].start, want[i].end)
		}
	}
}

func TestGenerateAssignsWithoutUnavailableRanges(t *testing.T) {
	start, _ := ParseDate("2026-01-01")
	end, _ := ParseDate("2026-01-04")

	result, err := Generate(Request{
		StartDate:       start,
		EndDate:         end,
		ShiftLengthDays: 2,
		Doctors: []Doctor{
			{ID: 1, Name: "Dr. Ada"},
			{ID: 2, Name: "Dr. Ben"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", result.Warnings)
	}
	if result.Assignments[0].Doctor.Name != "Dr. Ada" || result.Assignments[1].Doctor.Name != "Dr. Ben" {
		t.Fatalf("unexpected assignments: %#v", result.Assignments)
	}
}

func TestGenerateSkipsDoctorUnavailableForExactShift(t *testing.T) {
	start, _ := ParseDate("2026-01-01")
	end, _ := ParseDate("2026-01-06")
	unavailableStart, _ := ParseDate("2026-01-01")
	unavailableEnd, _ := ParseDate("2026-01-03")

	result, err := Generate(Request{
		StartDate:       start,
		EndDate:         end,
		ShiftLengthDays: 3,
		Doctors: []Doctor{
			{ID: 1, Name: "Dr. Ada", Unavailable: []DateRange{{Start: unavailableStart, End: unavailableEnd}}},
			{ID: 2, Name: "Dr. Ben"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Assignments[0].Doctor == nil || result.Assignments[0].Doctor.Name != "Dr. Ben" {
		t.Fatalf("first shift assigned to %#v, want Dr. Ben", result.Assignments[0].Doctor)
	}
}

func TestGenerateTreatsPartialOverlapAsUnavailable(t *testing.T) {
	start, _ := ParseDate("2026-01-01")
	end, _ := ParseDate("2026-01-03")
	unavailableStart, _ := ParseDate("2026-01-02")
	unavailableEnd, _ := ParseDate("2026-01-02")

	result, err := Generate(Request{
		StartDate:       start,
		EndDate:         end,
		ShiftLengthDays: 3,
		Doctors: []Doctor{
			{ID: 1, Name: "Dr. Ada", Unavailable: []DateRange{{Start: unavailableStart, End: unavailableEnd}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Assignments[0].Doctor != nil {
		t.Fatalf("assignment = %#v, want unassigned", result.Assignments[0].Doctor)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one warning", result.Warnings)
	}
}

func TestGenerateBalancesAssignments(t *testing.T) {
	start, _ := ParseDate("2026-01-01")
	end, _ := ParseDate("2026-01-04")

	result, err := Generate(Request{
		StartDate:       start,
		EndDate:         end,
		ShiftLengthDays: 1,
		Doctors: []Doctor{
			{ID: 1, Name: "Dr. Ada"},
			{ID: 2, Name: "Dr. Ben"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	for _, assignment := range result.Assignments {
		if assignment.Doctor == nil {
			t.Fatalf("expected all shifts to be assigned: %#v", assignment)
		}
		counts[assignment.Doctor.Name]++
	}
	if counts["Dr. Ada"] != 2 || counts["Dr. Ben"] != 2 {
		t.Fatalf("counts = %v, want balanced 2/2", counts)
	}
}

func TestParseForm(t *testing.T) {
	values := url.Values{
		"schedule_start":             {mustDate(t, "2026-01-01")},
		"schedule_end":               {mustDate(t, "2026-12-31")},
		"shift_length_days":          {"7"},
		"doctor_ids":                 {"1"},
		"doctor_1_name":              {"Dr. Ada"},
		"doctor_1_unavailable_start": {"2026-03-01"},
		"doctor_1_unavailable_end":   {"2026-03-07"},
	}

	req, err := ParseForm(values)
	if err != nil {
		t.Fatal(err)
	}
	if req.Doctors[0].Name != "Dr. Ada" || len(req.Doctors[0].Unavailable) != 1 {
		t.Fatalf("unexpected request: %#v", req)
	}
}
