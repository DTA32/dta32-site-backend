package importer

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// WatchedFilm is one row of a Letterboxd export's watched.csv, with its rating from ratings.csv.
type WatchedFilm struct {
	Title  string
	Year   *int
	Link   string // https://boxd.it/…
	Rating *float64
}

// ReadLetterboxd reads watched.csv and ratings.csv from an unzipped Letterboxd export.
func ReadLetterboxd(dir string) ([]WatchedFilm, error) {
	watched, err := readCSV(filepath.Join(dir, "watched.csv"), "Name", "Year", "Letterboxd URI")
	if err != nil {
		return nil, err
	}
	rated, err := readCSV(filepath.Join(dir, "ratings.csv"), "Letterboxd URI", "Rating")
	if err != nil {
		return nil, err
	}
	ratings := map[string]float64{}
	for _, r := range rated {
		if ratings[r[0]], err = strconv.ParseFloat(r[1], 64); err != nil {
			return nil, fmt.Errorf("ratings.csv: %w", err)
		}
	}
	films := make([]WatchedFilm, 0, len(watched))
	for _, r := range watched {
		f := WatchedFilm{Title: r[0], Link: r[2]}
		if r[1] != "" { // unreleased films have none
			y, err := strconv.Atoi(r[1])
			if err != nil {
				return nil, fmt.Errorf("watched.csv: %w", err)
			}
			f.Year = &y
		}
		if rating, ok := ratings[f.Link]; ok {
			f.Rating = &rating
		}
		films = append(films, f)
	}
	return films, nil
}

// readCSV returns the named columns of every row, in that order.
func readCSV(path string, columns ...string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	index := make([]int, len(columns))
	for i, c := range columns {
		if index[i] = slices.Index(rows[0], c); index[i] < 0 {
			return nil, fmt.Errorf("%s has no %q column", path, c)
		}
	}
	out := make([][]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		picked := make([]string, len(columns))
		for i, j := range index {
			picked[i] = row[j]
		}
		out = append(out, picked)
	}
	return out, nil
}
