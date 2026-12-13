package session

import (
	"bufio"
	"context"
	"io"
	"os"
	"slices"
	"strings"
)

// LogSearchPageSize bounds the number of matching entries loaded into memory.
const LogSearchPageSize = 400

// LogSearchOptions selects a page within an optional archive snapshot.
type LogSearchOptions struct {
	Skip   int   // Matches after the page; negative selects the first page.
	Before int64 // Exclusive byte offset; zero captures the current end of file.
	// Previous is an immutable page from the same append-only session.
	Previous *LogSearchResult
}

// LogSearchResult contains a bounded page of matches from the complete archive.
// Skip counts matches after the page, so zero follows the most recent matches.
type LogSearchResult struct {
	Lines   []string
	Matches int
	Skip    int
	Before  int64
	file    os.FileInfo
	query   string
}

// SearchLogs scans only the current session's archive, with constant memory.
// A negative skip selects the first page. Scans stop at the size captured at open.
func SearchLogs(
	ctx context.Context,
	path, query string,
	options LogSearchOptions,
) (LogSearchResult, error) {
	var result LogSearchResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	file, err := openLogFile(path)
	if err != nil {
		return result, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return result, err
	}
	result.Before = info.Size()
	if options.Before > 0 {
		result.Before = min(result.Before, options.Before)
	}
	result.query = strings.ToLower(strings.TrimSpace(query))
	result.file = info
	previous := options.Previous
	if previous != nil && (previous.query != result.query || previous.file == nil ||
		!os.SameFile(previous.file, info) || previous.Before > result.Before) {
		previous = nil
	}
	scan := func(offset int64, visit func(string)) error {
		scanner := bufio.NewScanner(io.NewSectionReader(file, offset, result.Before-offset))
		scanner.Buffer(make([]byte, 8192), 16384)
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				return err
			}
			line := scanner.Text()
			if strings.Contains(strings.ToLower(line), result.query) {
				visit(line)
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return scanner.Err()
	}
	if options.Skip == 0 {
		var offset int64
		if previous != nil && previous.Skip == 0 && previous.Before > 0 {
			// Re-evaluate partial lines on the next scan.
			var last [1]byte
			if _, err := file.ReadAt(last[:], previous.Before-1); err == nil && last[0] == '\n' {
				offset = previous.Before
				result.Matches = previous.Matches
				result.Lines = slices.Clone(previous.Lines)
			}
		}
		// A ring keeps only the latest page during the single forward scan.
		next := 0
		err := scan(offset, func(line string) {
			result.Matches++
			if len(result.Lines) < LogSearchPageSize {
				result.Lines = append(result.Lines, line)
				return
			}
			result.Lines[next] = line
			next = (next + 1) % LogSearchPageSize
		})
		if next != 0 {
			result.Lines = slices.Concat(result.Lines[next:], result.Lines[:next])
		}
		return result, err
	}
	if previous != nil && previous.Before == result.Before {
		result.Matches = previous.Matches
	} else if err := scan(0, func(string) { result.Matches++ }); err != nil {
		return result, err
	}
	skip := options.Skip
	if skip < 0 {
		skip = max(0, result.Matches-1) / LogSearchPageSize * LogSearchPageSize
	}
	result.Skip = min(max(0, skip), max(0, result.Matches-1))
	end := result.Matches - result.Skip
	start := max(0, end-LogSearchPageSize)
	index := 0
	err = scan(0, func(line string) {
		if index >= start && index < end {
			result.Lines = append(result.Lines, line)
		}
		index++
	})
	return result, err
}
