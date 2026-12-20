package infra

import (
	"encoding/json"
	"os"
	"path/filepath"

	"mcgrid/app"
	"mcgrid/domain"
	"mcgrid/infra/mqtt"
)

// FileStore is for a single writer. A complete checkpoint replaces the old
// version only after the temporary file on the same volume has been synced.
type FileStore struct{ Path string }

func (f FileStore) Load() ([]app.Record, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	var records []app.Record
	err = json.Unmarshal(b, &records)
	return records, err
}
func (f FileStore) Save(records []app.Record) error {
	dir := filepath.Dir(f.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".stations-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(records)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), f.Path)
}

type V2 struct{}

func (V2) Validate(b domain.Broker) error { return mqtt.ValidateBroker(b) }
func (V2) Open() app.Publisher            { return mqtt.NewPublisher() }
func (V2) Report(s domain.Station, st *domain.State, seq int64) (string, []byte, error) {
	b, err := json.Marshal(mqtt.Encode(s, st, seq))
	return mqtt.Topic(s), b, err
}
