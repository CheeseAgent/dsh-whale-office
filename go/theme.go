package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Holiday theme resolution. Solar-date festivals are exact; the lunar windows
// (春节/中秋) use the published Gregorian dates of Chinese New Year and
// Mid-Autumn Festival for 2024-2036 (Windows' ChineseLunisolarCalendar is not
// reachable from pure Go without cgo). Outside that range -> default.

var cnyDates = map[int][3]int{
	2024: {2, 10}, 2025: {1, 29}, 2026: {2, 17}, 2027: {2, 6}, 2028: {1, 26},
	2029: {2, 13}, 2030: {2, 3}, 2031: {1, 23}, 2032: {2, 11}, 2033: {1, 31},
	2034: {2, 19}, 2035: {2, 8}, 2036: {1, 28},
}

var midAutumnDates = map[int][3]int{
	2024: {9, 17}, 2025: {10, 6}, 2026: {9, 25}, 2027: {9, 15}, 2028: {10, 3},
	2029: {9, 22}, 2030: {9, 12}, 2031: {10, 1}, 2032: {9, 19}, 2033: {9, 8},
	2034: {9, 27}, 2035: {9, 16}, 2036: {10, 4},
}

func getHolidayTheme(t time.Time) string {
	m := int(t.Month())
	d := t.Day()
	switch {
	case m == 12 && d >= 18 && d <= 27:
		return "christmas"
	case (m == 10 && d >= 25) || (m == 11 && d <= 2):
		return "halloween"
	case (m == 3 && d >= 20) || (m == 4 && d <= 15):
		return "sakura_spring"
	case m == 2 && d >= 12 && d <= 16:
		return "valentine"
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location())
	if cny, ok := cnyDates[t.Year()]; ok {
		cnyDay := time.Date(t.Year(), time.Month(cny[0]), cny[1], 12, 0, 0, 0, t.Location())
		// 腊月廿八..正月十五
		if !day.Before(cnyDay.AddDate(0, 0, -3)) && !day.After(cnyDay.AddDate(0, 0, 14)) {
			return "lunar_new_year"
		}
	}
	if ma, ok := midAutumnDates[t.Year()]; ok {
		maDay := time.Date(t.Year(), time.Month(ma[0]), ma[1], 12, 0, 0, 0, t.Location())
		if !day.Before(maDay.AddDate(0, 0, -3)) && !day.After(maDay.AddDate(0, 0, 3)) {
			return "mid_autumn"
		}
	}
	return "default"
}

func resolveThemeChoice(choice string, now time.Time) string {
	if choice == "auto" {
		return getHolidayTheme(now)
	}
	if _, ok := ThemeFiles[choice]; ok {
		return choice
	}
	return "default"
}

// loadThemeChoice reads %LOCALAPPDATA%\dsh-whale-pet\theme.txt.
func (w *World) loadThemeChoice() string {
	path := filepath.Join(w.LaDataDir, "theme.txt")
	raw, err := os.ReadFile(path)
	choice := "auto"
	if err == nil {
		s := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
		if s == "auto" {
			choice = s
		} else if _, ok := ThemeFiles[s]; ok {
			choice = s
		}
	}
	return choice
}

// setThemeChoice switches theme, re-resolves prop collisions and persists.
func (w *World) setThemeChoice(choice string, now time.Time) {
	if choice != "auto" {
		if _, ok := ThemeFiles[choice]; !ok {
			return
		}
	}
	resolved := resolveThemeChoice(choice, now)
	if _, ok := ThemeFiles[resolved]; !ok {
		return
	}
	w.ThemeChoice = choice
	w.ThemeName = resolved
	w.resolvePropCollisions()
	w.rebuildAllStationPaths()
	w.rerouteAfterLayoutChange(w.NowMs)
	_ = w.saveDataFile("theme.txt", []byte(choice))
	logf("theme choice=%s resolved=%s", choice, resolved)
}
