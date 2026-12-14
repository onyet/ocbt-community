package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Entry struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Log retains a bounded live history and two rotating JSONL files.
type Log struct {
	mu      sync.Mutex
	file    *os.File
	path    string
	entries []Entry
	seq     int64
	size    int64
}

func NewLog(dir string) (*Log, error) {
	path := filepath.Join(dir, "runtime.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Log{file: f, path: path, size: info.Size(), entries: make([]Entry, 0)}, nil
}

func (l *Log) Add(level, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e := Entry{ID: l.seq, Time: time.Now().UTC(), Level: level, Message: message}
	l.entries = append(l.entries, e)
	if len(l.entries) > 200 {
		l.entries = l.entries[len(l.entries)-200:]
	}
	line, _ := json.Marshal(e)
	line = append(line, '\n')
	if l.size > 5*1024*1024 {
		l.file.Close()
		_ = os.Remove(l.path + ".1")
		if err := os.Rename(l.path, l.path+".1"); err != nil {
			fmt.Fprintln(os.Stderr, "Rotasi log:", err)
		}
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			l.file = f
			info, _ := f.Stat()
			l.size = info.Size()
		}
	}
	n, err := l.file.Write(line)
	l.size += int64(n)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Menulis log:", err)
	}
	fmt.Fprintf(os.Stderr, "%s %-5s %s\n", e.Time.Format(time.RFC3339), level, message)
}

func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry{}, l.entries...)
}

func (l *Log) Close() error { l.mu.Lock(); defer l.mu.Unlock(); return l.file.Close() }
