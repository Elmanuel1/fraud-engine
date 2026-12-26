package bankfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Fingerprints gives {file: SHA-256} for every file that Play reads, so anyone can tell later whether one has changed.
func Fingerprints(folder string) (map[string]string, error) {
	prints := map[string]string{}
	for _, name := range []string{"customers.csv", "events.csv", "fraud_reports.csv", "transactions.csv"} {
		sum, err := fingerprint(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		prints[name] = sum
	}
	sum, err := fingerprint(filepath.Join(folder, "watchlist.csv"))
	if errors.Is(err, os.ErrNotExist) {
		return prints, nil
	}
	prints["watchlist.csv"] = sum
	return prints, err
}

func fingerprint(path string) (sum string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return hex.EncodeToString(hash.Sum(nil)), err
}
