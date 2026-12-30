package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

func (f *Fastings) Report() {
	clearScreen()
	fmt.Println(Cyan + "VK-FASTING 1.0" + Reset)
	fmt.Println(Cyan + "------------------------" + Reset)
	f.PrintYearStats()
	f.PrintSinceLastFast()
	fmt.Println()
	f.PrintLastFasts(10)
	fmt.Println(Cyan + "\n< add, update, delete, undo >" + Reset)
}

func (f Fastings) PrintLastFasts(n int) {
	fasts := f.FASTINGS
	if len(fasts) == 0 {
		fmt.Println("No fasts recorded yet.")
		return
	}

	first := 0 // index of the first fast to show
	if len(fasts) > n {
		first = len(fasts) - n
	}

	fmt.Printf("Last %d fasts\n\n", len(fasts)-first)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ID\tSTART\tEND\tDURATION\tBREAK\tWEIGHT\tCHANGE")
	fmt.Fprintln(w, "--\t-----\t---\t--------\t-----\t------\t------")

	var prevKg float64
	havePrev := false
	var prevEnd time.Time

	// go through all fasts so the first row shown has previous values
	for i, x := range fasts {
		gap := "-"
		if start, err := parseTime(x.START); err == nil && !prevEnd.IsZero() && !start.Before(prevEnd) {
			gap = formatDuration(start.Sub(prevEnd))
		}
		// an unreadable END gives a zero time, so the next break shows "-"
		prevEnd, _ = parseTime(x.END)

		change := "-"
		if kg, ok := parseWeight(x.WEIGHT); ok {
			if havePrev {
				diff := kg - prevKg
				change = fmt.Sprintf("%+.1f kg", diff)
				if diff > 0 {
					change = "\033[31m" + change + Reset // gain: red
				} else if diff < 0 {
					change = "\033[32m" + change + Reset // loss: green
				}
			}
			prevKg, havePrev = kg, true
		}
		if i < first {
			continue
		}

		end := x.END
		if end == "" {
			end = "(ongoing)"
		}
		duration := "-"
		if x.DURATION != "" {
			duration = x.DURATION + " days"
		}
		weight := "-"
		if x.WEIGHT != "" {
			weight = x.WEIGHT + " kg"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			x.ID, x.START, end, duration, gap, weight, change)
	}
	w.Flush()
}

func (f Fastings) PrintSinceLastFast() {
	var last time.Time
	for _, x := range f.FASTINGS {
		end, err := parseTime(x.END)
		if err == nil && end.After(last) {
			last = end
		}
	}
	if last.IsZero() {
		return
	}

	today, err := parseTime(time.Now().Format(timeLayout))
	if err != nil {
		return
	}

	day := 24 * time.Hour
	days := int(today.Sub(last).Round(day) / day)
	if days >= 0 {
		fmt.Printf("\n\033[33mDays since last fast: %d%s\n", days, Reset)
	}
}

func clearScreen() {

	var cmd *exec.Cmd

	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "cls")
	} else {
		cmd = exec.Command("clear")
	}

	cmd.Stdout = os.Stdout

	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error clearing screen:", err)
	}
}

type weightRange struct {
	first, last     float64
	firstAt, lastAt time.Time
}

func (r *weightRange) add(at time.Time, kg float64) {
	if r.firstAt.IsZero() || at.Before(r.firstAt) {
		r.first, r.firstAt = kg, at
	}
	if r.lastAt.IsZero() || !at.Before(r.lastAt) {
		r.last, r.lastAt = kg, at
	}
}

func (r weightRange) columns() string {
	if r.firstAt.IsZero() {
		return "-\t-\t-"
	}
	return fmt.Sprintf("%.1f kg\t%.1f kg\t%+.1f kg", r.first, r.last, r.last-r.first)
}

type yearStats struct {
	count   int
	total   time.Duration
	longest time.Duration
	weight  weightRange
}

func (f Fastings) PrintYearStats() {
	if len(f.FASTINGS) == 0 {
		return
	}

	stats := map[int]*yearStats{}
	var allWeight weightRange
	var skipped []string

	for _, x := range f.FASTINGS {
		if x.END == "" {
			continue // ongoing fast, not counted yet
		}

		start, err1 := parseTime(x.START)
		end, err2 := parseTime(x.END)
		if err1 != nil || err2 != nil || end.Before(start) {
			skipped = append(skipped, fmt.Sprint(x.ID))
			continue
		}

		// a fast belongs to the year it started in
		s := stats[start.Year()]
		if s == nil {
			s = &yearStats{}
			stats[start.Year()] = s
		}

		d := end.Sub(start)
		s.count++
		s.total += d
		if d > s.longest {
			s.longest = d
		}

		// blank or unreadable weights are left out
		if kg, ok := parseWeight(x.WEIGHT); ok {
			s.weight.add(start, kg)
			allWeight.add(start, kg)
		}
	}

	years := make([]int, 0, len(stats))
	for y := range stats {
		years = append(years, y)
	}
	sort.Ints(years)

	fmt.Print("Fasts by year\n\n")

	var buf strings.Builder
	w := tabwriter.NewWriter(&buf, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "YEAR\tFASTS\tTOTAL\tAVERAGE\tLONGEST\tFIRST\tLAST\tCHANGE")
	fmt.Fprintln(w, "----\t-----\t-----\t-------\t-------\t-----\t----\t------")

	var allCount int
	var allTotal, allLongest time.Duration

	for _, y := range years {
		s := stats[y]
		fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\t%s\n", y, s.count,
			formatDuration(s.total),
			formatDuration(s.total/time.Duration(s.count)),
			formatDuration(s.longest),
			s.weight.columns())

		allCount += s.count
		allTotal += s.total
		if s.longest > allLongest {
			allLongest = s.longest
		}
	}

	if allCount > 0 {
		fmt.Fprintf(w, "ALL\t%d\t%s\t%s\t%s\t%s\n", allCount,
			formatDuration(allTotal),
			formatDuration(allTotal/time.Duration(allCount)),
			formatDuration(allLongest),
			allWeight.columns())
	}
	w.Flush()

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if allCount > 0 {
		i := len(lines) - 1 // ALL is the last line
		lines[i] = "\033[1;33m" + lines[i] + Reset
	}
	fmt.Println(strings.Join(lines, "\n"))

	if len(skipped) > 0 {
		fmt.Printf("\n%d fasts skipped (could not read dates), IDs: %s\n",
			len(skipped), strings.Join(skipped, ", "))
	}
}

func parseWeight(s string) (float64, bool) {
	kg, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	return kg, err == nil
}

func parseTime(s string) (time.Time, error) {
	return time.ParseInLocation(timeLayout, s, time.Local)
}

func formatDuration(d time.Duration) string {
	day := 24 * time.Hour
	return fmt.Sprintf("%dd", d.Round(day)/day)
}
