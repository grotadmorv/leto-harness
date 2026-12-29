package journal

import (
	"encoding/json"
	"os"
	"time"
)

type Exchange struct {
	At       time.Time `json:"at"`
	Question string    `json:"question"`
	Answer   string    `json:"answer"`
}

type Journal struct{ file *os.File }

func Open(id string) (*Journal, error) {
	file, err := os.OpenFile("data/journal/"+id+".jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Journal{file: file}, nil
}

func (j *Journal) Append(e Exchange) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = j.file.Write(append(line, '\n'))
	return err
}
