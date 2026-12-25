package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"strings"
)

// Owner names this copy of the app on this computer, for notes in a history
// folder that several copies share. It stays the same between starts and gives
// nothing away about the computer.
func (s *Store) Owner() string {
	computer, err := os.Hostname()
	if err != nil {
		slog.Warn("name of the computer unknown", "error", err)
	}
	return ownerName(s.randomID(), computer, s.dir)
}

// ownerName adds the computer and the folder to the random id, because the id is
// copied along when the data folder is.
func ownerName(id, computer, dir string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{id, computer, dir}, "\n")))
	return hex.EncodeToString(sum[:16])
}

// randomID is made at the first start and kept in the data folder.
func (s *Store) randomID() string {
	var id string
	path := s.Path("id.json")
	if err := ReadJSON(path, &id); err == nil && id != "" {
		return id
	}
	id = rand.Text()
	if err := WriteJSON(path, id); err != nil {
		slog.Warn("id not kept for the next start", "error", err)
	}
	return id
}
