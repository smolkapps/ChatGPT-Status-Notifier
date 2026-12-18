package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"syscall"
	"time"
)

type SeenRecord struct {
	ID         string    `json:"id"`
	Source     string    `json:"source"`
	Status     string    `json:"status"` // "pending", "responded", "updated", "dismissed", "noise_spam", "seeded"
	FirstSeen  time.Time `json:"first_seen"`
	UpdatedAt  time.Time `json:"updated_at"`
	Note       string    `json:"note,omitempty"`
	ReplyURL   string    `json:"reply_url,omitempty"`
	BranchName string    `json:"branch_name,omitempty"`
	PRURL      string    `json:"pr_url,omitempty"`
}

type State struct {
	Version          int                   `json:"version"`
	LastPollAt       time.Time             `json:"last_poll_at,omitempty"`
	LastVerifyAt     time.Time             `json:"last_verify_at,omitempty"`
	LastVerifyStatus string                `json:"last_verify_status,omitempty"`
	Seen             map[string]SeenRecord `json:"seen"`
}

type Store struct {
	Dir string
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	for _, sub := range []string{"pending", "reports"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("create state subdir %s: %w", sub, err)
		}
	}
	return &Store{Dir: dir}, nil
}

func (s *Store) statePath() string {
	return filepath.Join(s.Dir, "state.json")
}

func (s *Store) Load() (*State, error) {
	st := &State{
		Version: 1,
		Seen:    map[string]SeenRecord{},
	}
	data, err := os.ReadFile(s.statePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return nil, fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("parse state: %w", err)
	}
	if st.Seen == nil {
		st.Seen = map[string]SeenRecord{}
	}
	if st.Version == 0 {
		st.Version = 1
	}
	return st, nil
}

func (s *Store) Save(st *State) error {
	if st.Seen == nil {
		st.Seen = map[string]SeenRecord{}
	}
	st.Version = 1
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(s.statePath(), data, 0o600)
}

// Update acquires an exclusive advisory lock, reloads the latest state from disk,
// runs fn, and writes atomically so concurrent poll and verify runs never clobber each other.
func (s *Store) Update(fn func(*State) error) error {
	lockPath := filepath.Join(s.Dir, "state.lock")
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open state lock: %w", err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("flock state lock: %w", err)
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

	st, err := s.Load()
	if err != nil {
		return err
	}
	if err := fn(st); err != nil {
		return err
	}
	return s.Save(st)
}

var unsafeIDChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func SafeFilename(id string) string {
	clean := unsafeIDChars.ReplaceAllString(id, "_")
	if clean == "" {
		clean = "item"
	}
	if len(clean) > 120 {
		clean = clean[:120]
	}
	return clean
}

func (s *Store) PendingPath(id string) string {
	return filepath.Join(s.Dir, "pending", SafeFilename(id)+".json")
}

func (s *Store) SavePending(id string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(s.PendingPath(id), data, 0o600)
}

func (s *Store) LoadPending(id string, dst any) error {
	data, err := os.ReadFile(s.PendingPath(id))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func (s *Store) ListPendingFiles() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "pending"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		out = append(out, filepath.Join(s.Dir, "pending", e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

func (s *Store) SaveReport(name string, v any) (string, error) {
	path := filepath.Join(s.Dir, "reports", SafeFilename(name)+".json")
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := atomicWriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}
