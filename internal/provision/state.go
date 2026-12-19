package provision

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type Binding struct {
	ID      string `json:"id,omitempty"`
	Pending bool   `json:"pending,omitempty"`
}

type State map[string]Binding

// Lock keeps a plan and its execution consistent across local invocations, even
// when the state file is atomically replaced.
func Lock(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock provisioning state: %w", err)
	}
	return func() { f.Close() }, nil
}

func LoadState(path, guild string) (State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var disk struct {
		Guild    string
		Bindings State
	}
	if err := json.Unmarshal(b, &disk); err != nil {
		return nil, err
	}
	if disk.Guild != guild || disk.Bindings == nil {
		return nil, fmt.Errorf("state does not belong to selected guild %s", guild)
	}
	ids := map[string]bool{}
	for key, b := range disk.Bindings {
		if b.Pending && b.ID == "" {
			continue
		}
		if b.Pending || !Snowflake(b.ID) || b.ID == guild || ids[b.ID] {
			return nil, fmt.Errorf("invalid binding for %q", key)
		}
		ids[b.ID] = true
	}
	return disk.Bindings, nil
}

func SaveState(path, guild string, state State) error {
	b, err := json.MarshalIndent(struct {
		Guild    string
		Bindings State
	}{guild, state}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	return folder.Sync()
}
