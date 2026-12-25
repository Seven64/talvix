package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/files"
)

func (e *testEnv) fileRequest(method, path, token string, body []byte) (*http.Response, []byte) {
	e.t.Helper()
	req, err := http.NewRequest(method, e.url+path, bytes.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return res, data
}

func TestFiles(t *testing.T) {
	e := newEnv(t)
	e.grant(e.adminID, "BANK", map[string][]string{"transaction/FF_5": {"execute"}})
	other := e.addUser("other")
	e.grant(other, "BANK2", map[string][]string{"transaction/FF_5": {"execute"}})
	e.addUser("nobody")
	admin, second, nobody := e.login("admin", testPassword), e.login("other", testPassword), e.login("nobody", testPassword)

	content := []byte("a;b\r\n\x00\xff")
	res, data := e.fileRequest("POST", "/api/v1/files?code=FF_5&name=..%2F..%2Fk%C3%B6nto.csv", admin, content)
	var ref files.Ref
	if err := json.Unmarshal(data, &ref); err != nil || res.StatusCode != http.StatusCreated || ref.Name != "könto.csv" || ref.Size != int64(len(content)) {
		t.Fatalf("Upload: %d %s", res.StatusCode, data)
	}
	path := "/api/v1/files/" + ref.ID.String()
	res, data = e.fileRequest("GET", path, admin, nil)
	if res.StatusCode != http.StatusOK || !bytes.Equal(data, content) || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("Download: %d %q %v", res.StatusCode, data, res.Header)
	}
	for name, token := range map[string]string{"anderer Benutzer": second, "ohne Recht": nobody} {
		if res, _ := e.fileRequest("GET", path, token, nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: Status %d", name, res.StatusCode)
		}
	}
	foreign := newEnv(t)
	foreign.grant(foreign.adminID, "BANK", map[string][]string{"transaction/FF_5": {"execute"}})
	if res, _ := foreign.fileRequest("GET", path, foreign.login("admin", testPassword), nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("fremder Mandant: Status %d", res.StatusCode)
	}

	for _, c := range []struct {
		path, token string
		body        []byte
		status      int
	}{
		{"/api/v1/files?code=FF_5&name=x", nobody, content, http.StatusForbidden},
		{"/api/v1/files?name=x", admin, content, http.StatusBadRequest},
		{"/api/v1/files?code=GIBTSNICHT&name=x", admin, content, http.StatusBadRequest},
		{"/api/v1/files?code=FF_5&name=x", admin, nil, http.StatusBadRequest},
		{"/api/v1/files?code=FF_5&name=x", admin, make([]byte, files.MaxUpload+1), http.StatusRequestEntityTooLarge},
	} {
		if res, data := e.fileRequest("POST", c.path, c.token, c.body); res.StatusCode != c.status {
			t.Errorf("%s (%d Bytes): Status %d statt %d: %s", c.path, len(c.body), res.StatusCode, c.status, data)
		}
	}
}

// Archivierte Dateien schützt die Datenbank selbst vor Änderung und Löschung.
func TestArchiveImmutable(t *testing.T) {
	e := newEnv(t)
	for _, sql := range []string{`DELETE FROM stored_file`, `UPDATE stored_file SET name = 'x'`} {
		err := e.pool.WithTenant(context.Background(), e.tenantID, func(tx pgx.Tx) error {
			if _, err := files.Save(context.Background(), tx, e.tenantID, e.adminID, files.Archive, []string{"VF01"}, "r.pdf", "application/pdf", []byte("x")); err != nil {
				t.Fatal(err)
			}
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "unveraenderlich") {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
