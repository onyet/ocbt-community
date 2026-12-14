package migrator

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	reInsertHead = regexp.MustCompile(`(?is)^\s*INSERT\s+INTO\s+[` + "`" + `"]?(\w+)[` + "`" + `"]?\s*(?:\(([^)]*)\))?\s*VALUES\s*(.*)$`)
)

func parseInsertDump(path string) (map[string][]tableRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("berkas migrasi tidak dapat dibuka")
	}
	defer f.Close()
	out := map[string][]tableRow{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	var buf strings.Builder
	flush := func() error {
		line := strings.TrimSpace(buf.String())
		buf.Reset()
		if line == "" || !strings.HasPrefix(strings.ToUpper(line), "INSERT") {
			return nil
		}
		if !strings.HasSuffix(line, ";") {
			line += ";"
		}
		table, rows, err := parseInsertStatement(line)
		if err != nil {
			return err
		}
		if table != "" && len(rows) > 0 {
			out[strings.ToLower(table)] = append(out[strings.ToLower(table)], rows...)
		}
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "--") {
			continue
		}
		if buf.Len() == 0 && !strings.HasPrefix(strings.ToUpper(trim), "INSERT") {
			continue
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(line)
		if strings.Contains(line, ";") {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}
	if buf.Len() > 0 {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return out, scanner.Err()
}

func parseInsertStatement(stmt string) (string, []tableRow, error) {
	stmt = strings.TrimSpace(stmt)
	stmt = strings.TrimSuffix(stmt, ";")
	m := reInsertHead.FindStringSubmatch(stmt)
	if len(m) < 4 {
		return "", nil, nil
	}
	table := m[1]
	cols := splitCSV(m[2])
	for i := range cols {
		cols[i] = strings.Trim(cols[i], " `\"")
	}
	tuples, err := splitTuples(m[3])
	if err != nil {
		return table, nil, err
	}
	rows := make([]tableRow, 0, len(tuples))
	for _, tuple := range tuples {
		vals, err := splitSQLValues(tuple)
		if err != nil {
			return table, nil, err
		}
		row := tableRow{}
		if len(cols) == 0 {
			for i, v := range vals {
				row[fmt.Sprintf("c%d", i)] = v
			}
		} else {
			for i, col := range cols {
				if i < len(vals) {
					row[strings.ToLower(col)] = vals[i]
				}
			}
		}
		rows = append(rows, row)
	}
	return table, rows, nil
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func splitTuples(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	var out []string
	depth := 0
	start := -1
	inQuote := false
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				inQuote = false
			}
			continue
		}
		if c == '\'' || c == '"' {
			inQuote = true
			quote = c
			continue
		}
		if c == '(' {
			if depth == 0 {
				start = i + 1
			}
			depth++
			continue
		}
		if c == ')' {
			depth--
			if depth == 0 && start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		}
	}
	return out, nil
}

func splitSQLValues(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inQuote := false
	var quote byte
	escaped := false
	flush := func() {
		out = append(out, cur.String())
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if escaped {
				cur.WriteByte(c)
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				// look ahead for doubled quote
				if i+1 < len(s) && s[i+1] == quote {
					cur.WriteByte(quote)
					i++
					continue
				}
				inQuote = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if c == '\'' || c == '"' {
			inQuote = true
			quote = c
			continue
		}
		if c == ',' {
			flush()
			continue
		}
		if c == ' ' || c == '\n' || c == '\t' || c == '\r' {
			if cur.Len() == 0 {
				continue
			}
		}
		cur.WriteByte(c)
	}
	flush()
	for i := range out {
		v := strings.TrimSpace(out[i])
		if strings.EqualFold(v, "NULL") {
			out[i] = ""
		} else {
			out[i] = v
		}
	}
	return out, nil
}
