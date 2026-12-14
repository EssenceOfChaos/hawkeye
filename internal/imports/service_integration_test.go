package imports_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/imports"
	"hawkeye/internal/metrics"
	"hawkeye/internal/testutil"
)

const testSecret = "s3cret-check-password"

type storeEnv struct {
	pool *pgxpool.Pool
	svc  *imports.Service
	org  uuid.UUID
	user uuid.UUID
}

func newStoreEnv(t *testing.T) *storeEnv {
	t.Helper()
	pool := testutil.NewPoolSize(t, 5)
	e := &storeEnv{pool: pool, svc: imports.NewService(pool, testutil.SecretBox(), imports.Deps{}, metrics.New())}
	e.org = newOrg(t, pool)
	return e
}

func newOrg(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	return org
}

func samplePreview() imports.Preview {
	return imports.Preview{Source: "uptimerobot",
		Items: []imports.Item{{Ref: "ur:monitor:1", Kind: imports.KindMonitor, Name: "Shop", Outcome: imports.OutcomeChanged,
			Changes: []imports.Change{{Reason: imports.ReasonTimeoutCapped, Text: "Waits 15 seconds."}}}},
		Questions: []imports.Question{}, Notes: []imports.Note{}}
}

func TestSaveAndGet(t *testing.T) {
	e := newStoreEnv(t)
	p := samplePreview()
	st, err := e.svc.Save(t.Context(), e.org, uuid.Nil, p, imports.Secrets{"ur:monitor:1": testSecret})
	if err != nil {
		t.Fatal(err)
	}
	if st.ExpiresAt.Sub(st.CreatedAt).Hours() != 24 || st.Source != "uptimerobot" {
		t.Errorf("stored: %+v", st)
	}
	got, err := e.svc.Get(t.Context(), e.org, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Preview, p) {
		t.Errorf("preview read back:\n%+v\nwant\n%+v", got.Preview, p)
	}
	if _, err := e.svc.Get(t.Context(), newOrg(t, e.pool), st.ID); !errors.Is(err, imports.ErrNotFound) {
		t.Errorf("another organization: %v", err)
	}
}

func TestSecretsAreSealed(t *testing.T) {
	e := newStoreEnv(t)
	st, err := e.svc.Save(t.Context(), e.org, uuid.Nil, samplePreview(), imports.Secrets{"ur:monitor:1": testSecret})
	if err != nil {
		t.Fatal(err)
	}
	var sealed, preview string
	if err := e.pool.QueryRow(t.Context(), `SELECT secrets, preview::text FROM imports WHERE id = $1`, st.ID).Scan(&sealed, &preview); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sealed, "enc:v1:") || strings.Contains(sealed, testSecret) || strings.Contains(preview, testSecret) {
		t.Errorf("secrets %q, preview %q", sealed, preview)
	}
}

func TestGapsAreStored(t *testing.T) {
	e := newStoreEnv(t)
	p := samplePreview()
	st, err := e.svc.Save(t.Context(), e.org, uuid.Nil, p, imports.Secrets{})
	if err != nil {
		t.Fatal(err)
	}
	var g imports.Gaps
	if err := e.pool.QueryRow(t.Context(), `SELECT gaps FROM imports WHERE id = $1`, st.ID).Scan(&g); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, imports.CountGaps(p)) {
		t.Errorf("gaps %v, want %v", g, imports.CountGaps(p))
	}
}

func TestImportSourceIsUniquePerOrganization(t *testing.T) {
	e := newStoreEnv(t)
	other := newOrg(t, e.pool)
	insert := func(org uuid.UUID) (uuid.UUID, error) {
		var id uuid.UUID
		err := e.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, import_source, import_source_id)
			VALUES ($1, 'Site', 'https://example.com', 60, 'uptimerobot', 'ur:monitor:1') RETURNING id`, org).Scan(&id)
		return id, err
	}
	first, err := insert(e.org)
	if err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if _, err := insert(e.org); !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("a second in one organization: %v", err)
	}
	if _, err := insert(other); err != nil {
		t.Errorf("another organization: %v", err)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE id = $1`, first); err != nil {
		t.Fatal(err)
	}
	if _, err := insert(e.org); err != nil {
		t.Errorf("after the first was deleted: %v", err)
	}
	for _, table := range []string{"notification_settings", "maintenance_windows", "status_pages"} {
		var n int
		if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_indexes WHERE tablename = $1 AND indexdef LIKE '%import_source_id%' AND indexdef LIKE 'CREATE UNIQUE%'`,
			table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: unique import index %d, %v", table, n, err)
		}
	}
}

func TestLatestOpenImport(t *testing.T) {
	e := newStoreEnv(t)
	if _, err := e.svc.Latest(t.Context(), e.org); !errors.Is(err, imports.ErrNotFound) {
		t.Fatalf("none yet: %v", err)
	}
	first, err := e.svc.Save(t.Context(), e.org, uuid.Nil, samplePreview(), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.svc.Save(t.Context(), e.org, uuid.Nil, samplePreview(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET created_at = created_at - interval '1 hour' WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Save(t.Context(), newOrg(t, e.pool), uuid.Nil, samplePreview(), nil); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.Latest(t.Context(), e.org); err != nil || got.ID != second.ID {
		t.Fatalf("newest: %v %v, want %v", got.ID, err, second.ID)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET applied_at = now() WHERE id = $1`, second.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.Latest(t.Context(), e.org); err != nil || got.ID != first.ID {
		t.Fatalf("after applying the newest: %v %v, want %v", got.ID, err, first.ID)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET expires_at = now() - interval '1 minute' WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Latest(t.Context(), e.org); !errors.Is(err, imports.ErrNotFound) {
		t.Errorf("only applied and expired left: %v", err)
	}
}
