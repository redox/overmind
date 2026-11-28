package tui

import (
	"slices"
	"unicode"
)

type candidateMatch struct {
	Index      int
	Positions  []int
	exact      bool
	prefix     bool
	contiguous bool
	boundaries int
	leading    int
	gaps       int
	length     int
}

func rankSubsequence(query string, candidates []string) []candidateMatch {
	queryRunes := lowerRunes(query)
	if len(queryRunes) == 0 {
		matches := make([]candidateMatch, len(candidates))
		for index, candidate := range candidates {
			matches[index] = candidateMatch{Index: index, length: len([]rune(candidate))}
		}
		return matches
	}
	matches := make([]candidateMatch, 0, len(candidates))
	for index, candidate := range candidates {
		candidateRunes := []rune(candidate)
		positions, ok := bestSubsequencePositions(queryRunes, candidateRunes)
		if !ok {
			continue
		}

		match := candidateMatch{
			Index:     index,
			Positions: positions,
			exact:     slices.Equal(queryRunes, lowerRunes(candidate)),
			length:    len(candidateRunes),
		}
		if len(positions) > 0 {
			match.leading = positions[0]
			match.prefix = positions[0] == 0
			match.contiguous = true
			for _, position := range positions {
				if wordBoundary(candidateRunes, position) {
					match.boundaries++
				}
			}
			for i := 1; i < len(positions); i++ {
				gap := positions[i] - positions[i-1] - 1
				match.gaps += gap
				if gap != 0 {
					match.contiguous = false
					match.prefix = false
				}
			}
		}
		matches = append(matches, match)
	}

	slices.SortStableFunc(matches, func(a, b candidateMatch) int {
		switch {
		case a.exact != b.exact:
			return compareBool(a.exact, b.exact)
		case a.prefix != b.prefix:
			return compareBool(a.prefix, b.prefix)
		case a.boundaries != b.boundaries:
			return b.boundaries - a.boundaries
		case a.contiguous != b.contiguous:
			return compareBool(a.contiguous, b.contiguous)
		case a.leading != b.leading:
			return a.leading - b.leading
		case a.gaps != b.gaps:
			return a.gaps - b.gaps
		case a.length != b.length:
			return a.length - b.length
		default:
			return a.Index - b.Index
		}
	})
	return matches
}

func bestSubsequencePositions(query []rune, candidate []rune) ([]int, bool) {
	if len(query) == 0 {
		return nil, true
	}

	states := make([][]int, len(candidate))
	for position, r := range candidate {
		if unicode.ToLower(r) == query[0] {
			states[position] = []int{position}
		}
	}
	for queryIndex := 1; queryIndex < len(query); queryIndex++ {
		next := make([][]int, len(candidate))
		for position, r := range candidate {
			if unicode.ToLower(r) != query[queryIndex] {
				continue
			}
			for previous := 0; previous < position; previous++ {
				if states[previous] == nil {
					continue
				}
				positions := append(slices.Clone(states[previous]), position)
				if betterPositions(candidate, positions, next[position]) {
					next[position] = positions
				}
			}
		}
		states = next
	}

	var best []int
	for _, positions := range states {
		if positions != nil && betterPositions(candidate, positions, best) {
			best = positions
		}
	}
	return best, best != nil
}

func betterPositions(candidate []rune, positions, current []int) bool {
	if current == nil {
		return true
	}
	boundaries, gaps := positionQuality(candidate, positions)
	currentBoundaries, currentGaps := positionQuality(candidate, current)
	switch {
	case boundaries != currentBoundaries:
		return boundaries > currentBoundaries
	case gaps != currentGaps:
		return gaps < currentGaps
	case positions[0] != current[0]:
		return positions[0] < current[0]
	default:
		return slices.Compare(positions, current) < 0
	}
}

func positionQuality(candidate []rune, positions []int) (boundaries, gaps int) {
	for i, position := range positions {
		if wordBoundary(candidate, position) {
			boundaries++
		}
		if i > 0 {
			gaps += position - positions[i-1] - 1
		}
	}
	return boundaries, gaps
}

func wordBoundary(candidate []rune, position int) bool {
	if position == 0 {
		return true
	}
	previous := candidate[position-1]
	return !unicode.IsLetter(previous) && !unicode.IsNumber(previous)
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

func lowerRunes(value string) []rune {
	runes := []rune(value)
	for i, r := range runes {
		runes[i] = unicode.ToLower(r)
	}
	return runes
}

func rankCommands(query string, commands []paletteCommand) []paletteCommand {
	titles := make([]string, len(commands))
	for i, command := range commands {
		titles[i] = command.title
	}
	matches := rankSubsequence(query, titles)
	ranked := make([]paletteCommand, 0, len(matches))
	for _, match := range matches {
		ranked = append(ranked, commands[match.Index])
	}
	return ranked
}
