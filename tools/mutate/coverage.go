package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type block struct {
	startLine, startCol, endLine, endCol, count int
}

func (b block) contains(line, col int) bool {
	after := line > b.startLine || (line == b.startLine && col >= b.startCol)
	before := line < b.endLine || (line == b.endLine && col <= b.endCol)
	return after && before
}

type suite struct {
	path   string
	took   time.Duration
	blocks map[string][]block
}

func (s *suite) read(profile string) error {
	f, err := os.Open(profile)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "mode:") {
			continue
		}
		i := strings.LastIndexByte(line, ':')
		if i < 0 {
			return fmt.Errorf("%s: %q is not a coverage line", profile, line)
		}
		var b block
		var statements int
		if _, err := fmt.Sscanf(line[i+1:], "%d.%d,%d.%d %d %d", &b.startLine, &b.startCol, &b.endLine, &b.endCol, &statements, &b.count); err != nil {
			return fmt.Errorf("%s: %q: %w", profile, line, err)
		}
		s.blocks[line[:i]] = append(s.blocks[line[:i]], b)
	}
	return scan.Err()
}

func (s *suite) runs(m mutant) bool {
	blocks, linked := s.blocks[m.pkg+"/"+filepath.Base(m.file)]
	if !linked {
		return false
	}
	known := false
	for _, b := range blocks {
		if b.contains(m.line, m.col) {
			if b.count > 0 {
				return true
			}
			known = true
		}
	}
	return !known
}
