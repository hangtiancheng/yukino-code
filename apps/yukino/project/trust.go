package project

import (
	"database/sql"
	"errors"
	"regexp"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

// Trust binds a canonical project directory to a host-computed execution manifest.
type Trust struct {
	cwd, identity, fingerprint string
}

func NewTrust(cwd, fingerprint string) (*Trust, error) {
	if !digestPattern.MatchString(fingerprint) {
		return nil, errors.New("invalid project fingerprint")
	}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return nil, err
	}
	key, err := storage.ProjectKey(canonical)
	if err != nil {
		return nil, err
	}
	return &Trust{canonical, key, fingerprint}, nil
}

func (t *Trust) Granted() (bool, error) {
	var granted bool
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT EXISTS(SELECT 1 FROM trust_grants WHERE identity=? AND cwd=? AND fingerprint=?)", t.identity, t.cwd, t.fingerprint).Scan(&granted)
	})
	return granted, err
}

func (t *Trust) Grant() error {
	return storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO trust_grants(identity,cwd,fingerprint) VALUES(?,?,?) ON CONFLICT(identity) DO UPDATE SET cwd=excluded.cwd,fingerprint=excluded.fingerprint", t.identity, t.cwd, t.fingerprint)
		return err
	})
}

func (t *Trust) Remove() error {
	return storage.Update(func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM trust_grants WHERE identity=?", t.identity)
		return err
	})
}

// TrustRecord is a persisted grant binding a canonical cwd to one execution
// fingerprint.
type TrustRecord struct {
	Cwd         string
	Identity    string
	Fingerprint string
}

func ReadTrust(identity string) (*TrustRecord, error) {
	if !digestPattern.MatchString(identity) {
		return nil, errors.New(UnsafeTrustPathError)
	}
	var record *TrustRecord
	err := storage.Read(func(tx *sql.Tx) error {
		var cwd, id, fingerprint string
		err := tx.QueryRow("SELECT cwd,identity,fingerprint FROM trust_grants WHERE identity=?", identity).Scan(&cwd, &id, &fingerprint)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !digestPattern.MatchString(id) || !digestPattern.MatchString(fingerprint) {
			return nil
		}
		record = &TrustRecord{Cwd: cwd, Identity: id, Fingerprint: fingerprint}
		return nil
	})
	return record, err
}

func WriteTrust(cwd, identity, fingerprint string) error {
	if !digestPattern.MatchString(identity) || !digestPattern.MatchString(fingerprint) {
		return errors.New(UnsafeTrustPathError)
	}
	return storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO trust_grants(identity,cwd,fingerprint) VALUES(?,?,?) ON CONFLICT(identity) DO UPDATE SET cwd=excluded.cwd,fingerprint=excluded.fingerprint", identity, cwd, fingerprint)
		return err
	})
}

func RemoveTrust(identity string) error {
	if !digestPattern.MatchString(identity) {
		return errors.New(UnsafeTrustPathError)
	}
	return storage.Update(func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM trust_grants WHERE identity=?", identity)
		return err
	})
}
