package store

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Paket hazırlama durumları.
const (
	BuildQueued  = "queued"
	BuildRunning = "running"
	BuildReady   = "ready"
	BuildFailed  = "failed"
)

// PackageBuild, sunucunun satıcıdan indirip kütüphaneye eklediği paketin durumudur.
type PackageBuild struct {
	ID          string     `json:"id"`
	CatalogID   string     `json:"catalog_id"`
	Version     string     `json:"version"`
	Variant     string     `json:"variant"`
	Name        string     `json:"name"`
	Platform    string     `json:"platform"`
	Status      string     `json:"status"`
	Error       string     `json:"error"`
	Permanent   bool       `json:"-"`
	PackageID   *string    `json:"package_id"`
	Attempts    int        `json:"attempts"`
	NextAttempt *time.Time `json:"next_attempt_at"`
	RequestedBy string     `json:"requested_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	// Progress, indirme yüzdesidir (yalnızca hazırlanırken; bellekten eklenir).
	Progress int `json:"progress"`
}

const buildColumns = `id, catalog_id, version, variant, name, platform, status, error, permanent, package_id, attempts,
	next_attempt_at, requested_by, created_at, updated_at`

func scanBuild(row interface{ Scan(...any) error }) (*PackageBuild, error) {
	var b PackageBuild
	if err := row.Scan(&b.ID, &b.CatalogID, &b.Version, &b.Variant, &b.Name, &b.Platform, &b.Status, &b.Error, &b.Permanent,
		&b.PackageID, &b.Attempts, &b.NextAttempt, &b.RequestedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	return &b, nil
}

// EnsureBuild, paketin hazırlanmasını ister ve güncel durumu döner. Hazırsa (ve paketi
// silinmediyse) dokunmaz; başarısızsa yeniden deneme zamanı geldiyse veya force verildiyse
// yeniden kuyruğa alır.
func (s *Store) EnsureBuild(ctx context.Context, b PackageBuild, now time.Time, force bool) (*PackageBuild, error) {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO package_builds (catalog_id, version, variant, name, platform, status, requested_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'queued', $6, $7, $7) ON CONFLICT (catalog_id, version, variant) DO NOTHING`,
		b.CatalogID, b.Version, b.Variant, b.Name, b.Platform, b.RequestedBy, now); err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE package_builds b SET status = 'queued', error = '', permanent = false, package_id = NULL, updated_at = $4
		WHERE catalog_id = $1 AND version = $2 AND variant = $3 AND (
			(status = 'failed' AND ($5 OR (NOT permanent AND (next_attempt_at IS NULL OR next_attempt_at <= $4)))) OR
			(status = 'ready' AND NOT EXISTS (SELECT 1 FROM packages p WHERE p.id = b.package_id AND p.deleted_at IS NULL)))`,
		b.CatalogID, b.Version, b.Variant, now, force); err != nil {
		return nil, err
	}
	return scanBuild(s.pool.QueryRow(ctx, `SELECT `+buildColumns+` FROM package_builds
		WHERE catalog_id = $1 AND version = $2 AND variant = $3`, b.CatalogID, b.Version, b.Variant))
}

// ClaimBuild, sıradaki hazırlama işini alır; iş yoksa ErrNotFound döner.
func (s *Store) ClaimBuild(ctx context.Context, now time.Time) (*PackageBuild, error) {
	return scanBuild(s.pool.QueryRow(ctx, `
		UPDATE package_builds SET status = 'running', attempts = attempts + 1, updated_at = $1
		WHERE id = (SELECT id FROM package_builds WHERE status = 'queued' ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+buildColumns, now))
}

// FinishBuild, hazırlama sonucunu yazar. errMsg boşsa paket hazırdır.
func (s *Store) FinishBuild(ctx context.Context, id, packageID, errMsg string, permanent bool, next *time.Time, now time.Time) error {
	status := BuildReady
	if errMsg != "" {
		status = BuildFailed
	}
	_, err := s.pool.Exec(ctx, `UPDATE package_builds SET status = $2, package_id = $3, error = $4, permanent = $5,
		next_attempt_at = $6, updated_at = $7 WHERE id = $1`, id, status, nullableUUID(packageID), errMsg, permanent, next, now)
	return err
}

// ResetBuilds, sunucu kapanırken yarıda kalan hazırlamaları yeniden kuyruğa alır.
func (s *Store) ResetBuilds(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE package_builds SET status = 'queued' WHERE status = 'running'`)
	return err
}

// ListBuilds, son hazırlama işlerini döner; ids doluysa yalnızca o katalog kayıtlarınınkileri.
func (s *Store) ListBuilds(ctx context.Context, ids []string, limit int) ([]PackageBuild, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+buildColumns+` FROM package_builds
		WHERE $1::text[] IS NULL OR catalog_id = ANY($1)
		ORDER BY CASE status WHEN 'running' THEN 0 WHEN 'queued' THEN 1 ELSE 2 END, updated_at DESC LIMIT $2`, ids, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PackageBuild{}
	for rows.Next() {
		b, err := scanBuild(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

// CatalogPackages, katalog kaydından hazırlanmış silinmemiş paketleri yeniden eskiye döner.
func (s *Store) CatalogPackages(ctx context.Context, catalogID, variant string) ([]Package, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+packageColumns+` FROM packages
		WHERE catalog_id = $1 AND catalog_variant = $2 AND deleted_at IS NULL ORDER BY created_at DESC`, catalogID, variant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Package
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// PackageInOpenAction, paketin bitmemiş bir aksiyonda kullanılıp kullanılmadığını döner.
func (s *Store) PackageInOpenAction(ctx context.Context, id string) (bool, error) {
	var used bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM actions WHERE package_id = $1
		AND status IN ('pending_approval', 'active'))`, id).Scan(&used)
	return used, err
}

// AppGroup, filoda aynı ad, sürüm ve kaynakla kurulu uygulamaların özetidir.
type AppGroup struct {
	Platform   string
	Name       string
	Publisher  string
	Version    string
	Identifier string
	Source     string
	User       bool // kullanıcı profiline kurulu
	Machines   int
}

// AppGroups, aktif makinelerdeki uygulamaları gruplar (kapsama göre).
func (s *Store) AppGroups(ctx context.Context, scope []string) ([]AppGroup, error) {
	args := []any{}
	sc := ""
	if c := scopeCond("m.ad_ou", scope, func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }); c != "" {
		sc = " AND " + c
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.os_platform, a.name, max(a.publisher), a.version, a.identifier, a.source, a.scope LIKE 'user:%', count(DISTINCT a.machine_id)
		FROM installed_apps a JOIN machines m ON m.id = a.machine_id
		WHERE m.status = 'active' AND a.source <> 'pkg'`+sc+`
		GROUP BY m.os_platform, a.name, a.version, a.identifier, a.source, a.scope LIKE 'user:%'`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AppGroup])
}

// AppInstance, bir makinedeki uygulama kurulumu ve yükleyici seçimi için gereken bilgidir.
type AppInstance struct {
	MachineID  string
	Hostname   string
	OU         string
	GOARCH     string
	Name       string
	Version    string
	Publisher  string
	Identifier string
	Source     string
	AppArch    string
}

// AppInstances, verilen adlardaki makine geneli kurulumları döner (kapsama göre).
func (s *Store) AppInstances(ctx context.Context, platform string, names []string, scope []string) ([]AppInstance, error) {
	args := []any{platform, names}
	sc := ""
	if c := scopeCond("m.ad_ou", scope, func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }); c != "" {
		sc = " AND " + c
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.id::text, m.hostname, m.ad_ou, m.arch, a.name, a.version, a.publisher, a.identifier, a.source, a.arch
		FROM installed_apps a JOIN machines m ON m.id = a.machine_id
		WHERE m.status = 'active' AND m.os_platform = $1 AND a.name = ANY($2) AND a.source <> 'pkg'
		  AND a.scope NOT LIKE 'user:%'`+sc+` ORDER BY lower(m.hostname)`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AppInstance])
}

// RefRisk, bir uygulama sürümüne ("ad sürüm") bağlı açıkların özetidir.
type RefRisk struct {
	Ref     string
	CVEs    int
	MaxRisk float32
	KEV     bool
}

// AppRisks, uygulama kaynaklı açıkları uygulama sürümüne göre özetler.
func (s *Store) AppRisks(ctx context.Context) (map[string]RefRisk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.ref, count(DISTINCT v.cve_id), max(v.risk_score), bool_or(k.cve_id IS NOT NULL)
		FROM machine_vulnerabilities v JOIN machines m ON m.id = v.machine_id AND m.status = 'active'
		LEFT JOIN kev k ON k.cve_id = v.cve_id, unnest(v.refs) AS r(ref)
		WHERE 'app' = ANY (v.sources) GROUP BY r.ref`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RefRisk])
	if err != nil {
		return nil, err
	}
	out := make(map[string]RefRisk, len(list))
	for _, r := range list {
		out[r.Ref] = r
	}
	return out, nil
}

// MachineArchs, verilen platformdaki aktif makinelerin mimarisini döner; diğerleri atlanır.
func (s *Store) MachineArchs(ctx context.Context, platform string, ids []string) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, arch FROM machines WHERE id = ANY($1::uuid[]) AND status = 'active' AND os_platform = $2`, ids, platform)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, arch string
		if err := rows.Scan(&id, &arch); err != nil {
			return nil, err
		}
		out[id] = arch
	}
	return out, rows.Err()
}

// TargetHistory, bir makineye aynı içeriğin daha önce gönderilip gönderilmediğinin özetidir.
type TargetHistory struct {
	Open, Succeeded, Failed, Cancelled int
}

func collectHistory(rows pgx.Rows, err error) (map[string]TargetHistory, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]TargetHistory{}
	for rows.Next() {
		var id string
		var h TargetHistory
		if err := rows.Scan(&id, &h.Open, &h.Succeeded, &h.Failed, &h.Cancelled); err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, rows.Err()
}

const historySelect = `SELECT t.machine_id::text,
	count(*) FILTER (WHERE t.status IN ('pending', 'downloading', 'running')),
	count(*) FILTER (WHERE t.status = 'succeeded'),
	count(*) FILTER (WHERE t.status = 'failed'),
	count(*) FILTER (WHERE t.status = 'cancelled')
	FROM action_targets t JOIN actions a ON a.id = t.action_id `

// PackageHistory, paketin makine başına dağıtım geçmişidir.
func (s *Store) PackageHistory(ctx context.Context, packageID string) (map[string]TargetHistory, error) {
	return collectHistory(s.pool.Query(ctx, historySelect+`WHERE a.package_id = $1 GROUP BY t.machine_id`, packageID))
}

// PatchHistory, işletim sistemi güncellemesinin ajan üzerinden dağıtım geçmişidir.
func (s *Store) PatchHistory(ctx context.Context, updateID string) (map[string]TargetHistory, error) {
	return collectHistory(s.pool.Query(ctx, historySelect+`WHERE a.kind = 'deploy_patch' AND $1 = ANY (a.patches)
		AND a.created_at > now() - interval '60 days' GROUP BY t.machine_id`, updateID))
}

// DeployRequest, paketi hazırlanınca aksiyona dönüşecek dağıtım isteğidir.
type DeployRequest struct {
	ID         string          `json:"id"`
	CatalogID  string          `json:"catalog_id"`
	Name       string          `json:"name"`
	Status     string          `json:"status"`
	Error      string          `json:"error"`
	Request    json.RawMessage `json:"-"`
	ActionIDs  []string        `json:"action_ids"`
	UserID     *string         `json:"-"`
	Username   string          `json:"username"`
	SourceIP   string          `json:"-"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at"`
}

const deployColumns = `id, catalog_id, name, status, error, request, action_ids::text[], user_id::text, username, source_ip, created_at, finished_at`

func scanDeploy(row interface{ Scan(...any) error }) (*DeployRequest, error) {
	var d DeployRequest
	if err := row.Scan(&d.ID, &d.CatalogID, &d.Name, &d.Status, &d.Error, &d.Request, &d.ActionIDs, &d.UserID, &d.Username,
		&d.SourceIP, &d.CreatedAt, &d.FinishedAt); err != nil {
		return nil, notFound(err)
	}
	return &d, nil
}

// CreateDeployRequest, dağıtım isteğini kaydeder.
func (s *Store) CreateDeployRequest(ctx context.Context, d DeployRequest) (*DeployRequest, error) {
	return scanDeploy(s.pool.QueryRow(ctx, `INSERT INTO deploy_requests (catalog_id, name, request, user_id, username, source_ip, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+deployColumns,
		d.CatalogID, d.Name, d.Request, d.UserID, d.Username, d.SourceIP, d.CreatedAt))
}

// ListDeployRequests, istekleri döner; waiting true ise yalnızca bekleyenler (eskiden yeniye).
func (s *Store) ListDeployRequests(ctx context.Context, waiting bool, limit int) ([]DeployRequest, error) {
	q := `SELECT ` + deployColumns + ` FROM deploy_requests ORDER BY created_at DESC LIMIT $1`
	if waiting {
		q = `SELECT ` + deployColumns + ` FROM deploy_requests WHERE status = 'waiting' ORDER BY created_at LIMIT $1`
	}
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeployRequest{}
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// FinishDeployRequest, isteğin sonucunu yazar.
func (s *Store) FinishDeployRequest(ctx context.Context, id string, actions []string, errMsg string, now time.Time) error {
	status := "done"
	if errMsg != "" && len(actions) == 0 {
		status = "failed"
	}
	_, err := s.pool.Exec(ctx, `UPDATE deploy_requests SET status = $2, action_ids = $3::uuid[], error = $4, finished_at = $5
		WHERE id = $1`, id, status, nonNilStrings(actions), errMsg, now)
	return err
}

// RemediationRules, otomatik iyileştirme politikasının kurallarıdır.
type RemediationRules struct {
	// Mode: "auto" hemen dağıtır, "approval" aksiyonu onay bekler durumda oluşturur.
	Mode      string `json:"mode"`
	Apps      bool   `json:"apps"`
	OSPatches bool   `json:"os_patches"`
	// Trigger: "vulnerable" yalnızca bilinen açığı kapatan güncellemeler, "outdated" tüm güncellemeler.
	Trigger   string   `json:"trigger"`
	MinRisk   int      `json:"min_risk"`
	Platforms []string `json:"platforms"`
	// GroupIDs boşsa tüm aktif makineler hedeflenir.
	GroupIDs []string `json:"group_ids"`
	// Exclude, dokunulmayacak katalog kimlikleri ve güncelleme kimlikleridir.
	Exclude           []string `json:"exclude"`
	RespectWindows    bool     `json:"respect_windows"`
	PilotPercent      int      `json:"pilot_percent"`
	PilotHours        int      `json:"pilot_hours"`
	MinSuccessPercent int      `json:"min_success_percent"`
}

// RemediationPolicy, otomatik iyileştirme politikasıdır.
type RemediationPolicy struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	Rules      RemediationRules `json:"rules"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
	LastRunAt  *time.Time       `json:"last_run_at"`
	LastResult string           `json:"last_result"`
	Actions30d int              `json:"actions_30d"`
}

// ListPolicies, politikaları oluşturulma sırasıyla döner.
func (s *Store) ListPolicies(ctx context.Context) ([]RemediationPolicy, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id::text, p.name, p.enabled, p.rules, p.created_at, p.updated_at, p.last_run_at, p.last_result,
		(SELECT count(*)::int FROM actions a WHERE a.remediation_id = p.id AND a.created_at > now() - interval '30 days')
		FROM remediation_policies p ORDER BY p.created_at, p.name`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RemediationPolicy])
	if out == nil {
		out = []RemediationPolicy{}
	}
	return out, err
}

// SavePolicy, politikayı oluşturur (ID boşsa) veya günceller.
func (s *Store) SavePolicy(ctx context.Context, p RemediationPolicy, userID string) (string, error) {
	var id string
	var err error
	if p.ID == "" {
		err = s.pool.QueryRow(ctx, `INSERT INTO remediation_policies (name, enabled, rules, created_by) VALUES ($1, $2, $3, $4)
			RETURNING id::text`, p.Name, p.Enabled, p.Rules, nullableUUID(userID)).Scan(&id)
	} else {
		err = s.pool.QueryRow(ctx, `UPDATE remediation_policies SET name = $2, enabled = $3, rules = $4, updated_at = now()
			WHERE id = $1 RETURNING id::text`, p.ID, p.Name, p.Enabled, p.Rules).Scan(&id)
	}
	if isUniqueViolation(err) {
		return "", ErrConflict
	}
	return id, notFound(err)
}

// DeletePolicy, politikayı siler; oluşturduğu aksiyonlar geçmişte kalır.
func (s *Store) DeletePolicy(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM remediation_policies WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// PolicyRan, politikanın son çalışma özetini yazar.
func (s *Store) PolicyRan(ctx context.Context, id, result string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE remediation_policies SET last_run_at = $2, last_result = $3 WHERE id = $1`, id, at, result)
	return err
}

// MissingPatchInfo, güncellemenin adını ve platformunu döner (paket adı için).
func (s *Store) MissingPatchInfo(ctx context.Context, updateID string) (title, kb, platform string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT p.title, p.kb, m.os_platform FROM missing_patches p JOIN machines m ON m.id = p.machine_id
		WHERE p.update_id = $1 LIMIT 1`, updateID).Scan(&title, &kb, &platform)
	return title, kb, platform, notFound(err)
}
