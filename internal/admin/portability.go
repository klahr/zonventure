package admin

// Adventure export / import — moves a single adventure (metadata, its
// graph, the media the graph uses, and the avatar) between deployments
// as a zip archive.
//
// File shape:
//
//	zonventure-adventure-v1.zip
//	├── adventure.json     manifest (everything except the binaries)
//	├── avatar.<ext>       optional adventure cover
//	└── g<id>.<ext>        graph media, by the exporting instance's id
//
// The graph (the published version, or the draft when none is
// published) travels as a v2 envelope under "graph", with "graph_media"
// naming the file each of its media ids is in. An export from the
// classic editor — pages and no graph — is refused.
//
// Language, strict_assets, start_*, intro/outro and the look (colours,
// fonts, backdrop, style, its media with the graph's) all round-trip;
// what stays behind: the org id,
// shares, assignments, events / runs (those are deployment-local), and
// the cheat password, a secret of the instance it was set on.

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/klahr/zonventure/internal/adventure"
	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/graph"
	"github.com/klahr/zonventure/internal/graphstore"
	"github.com/klahr/zonventure/internal/httpx"
	"github.com/klahr/zonventure/internal/imageutil"
	"github.com/klahr/zonventure/internal/logx"
)

// adventureExportFormat tags the manifest so future format bumps are
// detectable. The importer rejects unknown values up front rather
// than partially-parsing an alien shape.
const adventureExportFormat = "zonventure-adventure-v1"

// maxImportZipBytes caps the multipart upload so a malicious operator
// can't OOM the server with an arbitrarily-large archive. 50 MiB is
// well above any reasonable adventure (puzzle media downscale to
// ~50 KB each via imageutil.Shrink, audio at a few MB at most), and
// the Shrink-on-import path enforces the same per-image cap as
// authoring uploads anyway.
const maxImportZipBytes = 50 << 20 // 50 MiB

// maxImportUncompressedBytes caps the total decompressed size of all
// entries in an adventure import. The compressed upload cap alone does
// not bound memory: a zip bomb of highly compressible entries can
// expand to many gigabytes. Media in a real export is already
// compressed, so twice the upload cap leaves ample headroom.
const maxImportUncompressedBytes int64 = 2 * maxImportZipBytes // 100 MiB

// maxImportZipEntries caps the number of entries in an adventure
// import archive.
const maxImportZipEntries = 10000

/* ---------------- Manifest shapes ---------------- */

type exportEnvelope struct {
	Format     string             `json:"format"`
	ExportedAt string             `json:"exported_at"`
	Adventure  exportAdventureDTO `json:"adventure"`
	// Graph is the adventure's graph, when it has one. Its media ids
	// are the exporting instance's; GraphMedia maps each to its file.
	Graph      *graph.Envelope    `json:"graph,omitempty"`
	GraphMedia []exportGraphMedia `json:"graph_media,omitempty"`
}

// exportGraphMedia is one adventure_media row the graph refers to.
type exportGraphMedia struct {
	ID       int64           `json:"id"`
	Kind     graph.MediaKind `json:"kind"`
	File     string          `json:"file"`
	MimeType string          `json:"mime_type"`
}

type exportAdventureDTO struct {
	Slug                 string           `json:"slug"`
	Title                string           `json:"title"`
	Description          string           `json:"description"`
	Author               string           `json:"author,omitempty"`
	OriginalAuthor       string           `json:"original_author,omitempty"`
	IntroText            string           `json:"intro_text,omitempty"`
	OutroText            string           `json:"outro_text,omitempty"`
	BuyerNote            string           `json:"buyer_note,omitempty"`
	Area                 string           `json:"area,omitempty"`
	Facts                *adventure.Facts `json:"facts,omitempty"`
	AccessNote           string           `json:"access_note,omitempty"`
	Language             string           `json:"language,omitempty"`
	StrictAssets         bool             `json:"strict_assets,omitempty"`
	StartLat             *float64         `json:"start_lat,omitempty"`
	StartLng             *float64         `json:"start_lng,omitempty"`
	StartLabel           string           `json:"start_label,omitempty"`
	StartRadiusM         *float64         `json:"start_radius_m,omitempty"`
	AccentColor          string           `json:"accent_color,omitempty"`
	AccentSecondaryColor string           `json:"accent_secondary_color,omitempty"`
	BackgroundColor      string           `json:"background_color,omitempty"`
	TextColor            string           `json:"text_color,omitempty"`
	SubmitBgColor        string           `json:"submit_bg_color,omitempty"`
	Font                 string           `json:"font,omitempty"`
	HeadingFont          string           `json:"heading_font,omitempty"`
	Corners              string           `json:"corners,omitempty"`
	Cards                string           `json:"cards,omitempty"`
	CardOutline          bool             `json:"card_outline,omitempty"`
	Avatar               *exportAssetRef  `json:"avatar,omitempty"`
	// Backdrop and Style name media by the exporting instance's ids, in
	// GraphMedia with the graph's.
	Backdrop *adventure.Backdrop `json:"backdrop,omitempty"`
	Style    *adventure.Style    `json:"style,omitempty"`
	// Lanes and Pages are what the classic editor exported. They are
	// read only to refuse such an export that has no graph.
	Lanes []json.RawMessage `json:"lanes,omitempty"`
	Pages []json.RawMessage `json:"pages,omitempty"`
}

type exportAssetRef struct {
	File     string `json:"file"`
	MimeType string `json:"mime_type"`
}

/* ---------------- Export ---------------- */

// ExportAdventure streams a zip archive of the named adventure.
// Auth: requireEditAdventure — only callers who can edit the
// adventure can export it (export carries the answer key + every
// hint body).
//
// GET /api/admin/adventures/{slug}/export
func (h *Handlers) ExportAdventure(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if _, ok := h.requireEditAdventure(w, r, slug); !ok {
		return
	}
	advID, err := adventureIDBySlug(r.Context(), h.DB, slug)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "unknown adventure")
		return
	}
	env, files, err := h.buildExport(r.Context(), advID)
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "export failed", err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+sanitiseFilename(slug)+`.zvadv.zip"`)
	zw := zip.NewWriter(w)
	mw, err := zw.Create("adventure.json")
	if err != nil {
		logx.Warn("admin.export.zip_manifest", "err", err.Error())
		return
	}
	enc := json.NewEncoder(mw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(env); err != nil {
		logx.Warn("admin.export.encode_manifest", "err", err.Error())
		return
	}
	for _, f := range files {
		fw, err := zw.Create(f.name)
		if err != nil {
			logx.Warn("admin.export.zip_file", "name", f.name, "err", err.Error())
			return
		}
		if _, err := fw.Write(f.bytes); err != nil {
			logx.Warn("admin.export.write_file", "name", f.name, "err", err.Error())
			return
		}
	}
	if err := zw.Close(); err != nil {
		logx.Warn("admin.export.zip_close", "err", err.Error())
	}
}

type exportFile struct {
	name  string
	bytes []byte
}

// buildExport runs every query the manifest needs and stages the
// asset bytes for the caller to stream into the zip. Pure DB-side;
// no http.ResponseWriter access so the caller can decide error
// shape.
func (h *Handlers) buildExport(ctx context.Context, advID int64) (exportEnvelope, []exportFile, error) {
	var (
		env exportEnvelope
		adv exportAdventureDTO
	)
	env.Format = adventureExportFormat
	env.ExportedAt = time.Now().UTC().Format(time.RFC3339)

	var (
		accent, accent2, bg, ink, submitBG sql.NullString
		startLat, startLng, startRadius    sql.NullFloat64
		avatarMime                         sql.NullString
		avatarContent                      []byte
		backdrop, style, facts             []byte
	)
	err := h.DB.QueryRowContext(ctx, `
		SELECT slug, title, description, author, original_author, intro_text, outro_text, buyer_note, area, facts, access_note,
		       accent_color, accent_secondary_color, background_color, text_color, submit_bg_color,
		       font, heading_font, corners, cards, card_outline, backdrop, look_style,
		       language, strict_assets,
		       start_lat, start_lng, start_label, start_radius_m,
		       avatar_mime_type, avatar_content
		FROM adventures WHERE id = $1
	`, advID).Scan(&adv.Slug, &adv.Title, &adv.Description, &adv.Author, &adv.OriginalAuthor,
		&adv.IntroText, &adv.OutroText, &adv.BuyerNote, &adv.Area, &facts, &adv.AccessNote,
		&accent, &accent2, &bg, &ink, &submitBG,
		&adv.Font, &adv.HeadingFont, &adv.Corners, &adv.Cards, &adv.CardOutline, &backdrop, &style,
		&adv.Language, &adv.StrictAssets,
		&startLat, &startLng, &adv.StartLabel, &startRadius,
		&avatarMime, &avatarContent)
	if err != nil {
		return env, nil, fmt.Errorf("load adventure: %w", err)
	}
	adv.AccentColor = accent.String
	adv.AccentSecondaryColor = accent2.String
	adv.BackgroundColor = bg.String
	adv.TextColor = ink.String
	adv.SubmitBgColor = submitBG.String
	if backdrop != nil {
		if err := json.Unmarshal(backdrop, &adv.Backdrop); err != nil {
			return env, nil, fmt.Errorf("decoding backdrop: %w", err)
		}
	}
	if style != nil {
		if err := json.Unmarshal(style, &adv.Style); err != nil {
			return env, nil, fmt.Errorf("decoding look_style: %w", err)
		}
	}
	var f adventure.Facts
	if err := json.Unmarshal(facts, &f); err != nil {
		return env, nil, fmt.Errorf("decoding facts: %w", err)
	}
	if f != (adventure.Facts{}) {
		adv.Facts = &f
	}
	if startLat.Valid {
		v := startLat.Float64
		adv.StartLat = &v
	}
	if startLng.Valid {
		v := startLng.Float64
		adv.StartLng = &v
	}
	if startRadius.Valid {
		v := startRadius.Float64
		adv.StartRadiusM = &v
	}

	files := []exportFile{}
	if avatarMime.Valid && len(avatarContent) > 0 {
		ext := extForMime(avatarMime.String)
		name := "avatar" + ext
		files = append(files, exportFile{name: name, bytes: avatarContent})
		adv.Avatar = &exportAssetRef{File: name, MimeType: avatarMime.String}
	}

	env.Adventure = adv

	g, err := exportableGraph(ctx, h.DB, advID)
	if err != nil {
		return env, nil, err
	}
	var mediaIDs []int64
	if g != nil {
		env.Graph = &graph.Envelope{Format: graph.FormatV2, Graph: *g}
		mediaIDs = g.MediaIDs()
	}
	// The look's picture, cover and sounds go with the graph's media.
	for _, id := range (adventure.Colors{Backdrop: adv.Backdrop, Style: adv.Style}).MediaIDs() {
		if !slices.Contains(mediaIDs, id) {
			mediaIDs = append(mediaIDs, id)
		}
	}
	for _, id := range mediaIDs {
		if id == 0 {
			continue
		}
		var (
			kind    string
			mime    string
			content []byte
		)
		if err := h.DB.QueryRowContext(ctx, `
			SELECT kind, mime_type, content FROM adventure_media
			WHERE id = $1 AND adventure_id = $2
		`, id, advID).Scan(&kind, &mime, &content); err != nil {
			return env, nil, fmt.Errorf("load graph media %d: %w", id, err)
		}
		name := fmt.Sprintf("g%d%s", id, extForMime(mime))
		files = append(files, exportFile{name: name, bytes: content})
		env.GraphMedia = append(env.GraphMedia, exportGraphMedia{
			ID: id, Kind: graph.MediaKind(kind), File: name, MimeType: mime,
		})
	}
	return env, files, nil
}

// exportableGraph is the graph an export carries: the published one, or
// the draft when none is published, or nil for an adventure with neither.
func exportableGraph(ctx context.Context, db *sql.DB, advID int64) (*graph.Graph, error) {
	s, err := graphstore.Published(ctx, db, advID)
	if err == nil {
		return s.Graph, nil
	}
	if !errors.Is(err, graphstore.ErrNotFound) {
		return nil, fmt.Errorf("load published graph: %w", err)
	}
	d, err := graphstore.LoadDraft(ctx, db, advID)
	if errors.Is(err, graphstore.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load draft graph: %w", err)
	}
	return d.Graph, nil
}

/* ---------------- Import ---------------- */

// ImportAdventure accepts a multipart form upload of a previously
// exported zip and creates a new adventure under the caller's org.
// The caller must be admin or org_admin (anyone with canAuthor on
// the destination org). Slug is taken from the manifest; ?slug=
// query-string overrides for collision avoidance.
//
// POST /api/admin/adventures/import
func (h *Handlers) ImportAdventure(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportZipBytes+(1<<20))
	if err := r.ParseMultipartForm(maxImportZipBytes); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad multipart form")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "file field required")
		return
	}
	defer f.Close()
	if hdr.Size > maxImportZipBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "archive too large")
		return
	}
	// Buffer the upload — archive/zip needs ReaderAt + Size.
	data, err := io.ReadAll(io.LimitReader(f, maxImportZipBytes+1))
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "read failed", err)
		return
	}
	if int64(len(data)) > maxImportZipBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "archive too large")
		return
	}
	manifestJSON, assets, err := splitImportZip(data)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	me, _ := auth.FromContext(r.Context())
	advID, slug, title, err := importEnvelopeJSON(r.Context(), h.DB, manifestJSON, r.URL.Query().Get("slug"), me, assets, false)
	if err != nil {
		// Validation failures and missing-asset references read as
		// "the client sent a bad archive" — 400 carries that. Any
		// other error is a server-side failure (DB hiccup, tx
		// commit) and reads as 500.
		var ie *importError
		if errors.As(err, &ie) {
			httpx.Error(w, ie.status, ie.Error())
			return
		}
		httpx.ServerErr(w, http.StatusInternalServerError, "import failed", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"slug":  slug,
		"id":    advID,
		"title": title,
	})
}

// ImportEnvelopeJSON imports an adventure from a parsed JSON manifest
// (the bytes that would otherwise sit at adventure.json inside a
// .zvadv.zip export). Used by callers that produce structured
// adventures programmatically — most notably the MCP server, where
// an LLM generates the manifest and binary assets get attached
// later through the arranger UI.
//
// overrideSlug, when non-empty, replaces the envelope's own slug
// (mirrors the multipart handler's ?slug= collision-avoidance
// path). Pass "" to use whatever the manifest carries.
//
// Asset references in the manifest (page images, hint audio,
// avatar) cannot be satisfied without a zip — page / hint asset
// references hard-fail the import; an avatar reference is silently
// skipped, matching the multipart handler's behaviour for an
// otherwise valid zip whose avatar entry is missing.
//
// Returns the new adventures.id, the slug it was written under,
// and the title from the manifest. On validation failure (bad
// slug, missing format tag, asset-missing) the error is an
// *importError carrying the appropriate HTTP status; the
// multipart handler maps that back to a 400, callers outside HTTP
// land can ignore the status and treat any error as fatal.
func ImportEnvelopeJSON(ctx context.Context, db *sql.DB, manifestJSON []byte, overrideSlug string, user auth.User) (advID int64, slug, title string, err error) {
	return importEnvelopeJSON(ctx, db, manifestJSON, overrideSlug, user, nil, false)
}

// ExportAdventureEnvelopeJSON returns the manifest JSON for the
// named adventure — same shape as adventure.json inside a
// .zvadv.zip export, ready to be fed back into ImportEnvelopeJSON.
// The binary asset blobs are NOT included (the model can't
// usefully consume them, and round-tripping megabytes of image
// content through every MCP read would be wasteful).
//
// Used by the MCP get_adventure tool. Caller is responsible for
// authorizing the slug first (the MCP tools use AuthorizeAdventureEdit).
func ExportAdventureEnvelopeJSON(ctx context.Context, db *sql.DB, advID int64) ([]byte, error) {
	h := &Handlers{DB: db}
	env, _, err := h.buildExport(ctx, advID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(env)
}

// importError carries an HTTP status alongside the message so the
// multipart handler can preserve its current 400 / 409 / 500
// distinctions while sharing the import core with non-HTTP callers.
type importError struct {
	status int
	msg    string
}

func (e *importError) Error() string { return e.msg }

func badRequestf(format string, a ...any) *importError {
	return &importError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, a...)}
}

func forbiddenf(format string, a ...any) *importError {
	return &importError{status: http.StatusForbidden, msg: fmt.Sprintf(format, a...)}
}

func conflictf(format string, a ...any) *importError {
	return &importError{status: http.StatusConflict, msg: fmt.Sprintf(format, a...)}
}

// splitImportZip walks the buffered upload, validates the entries
// have flat (non-traversing) names, and separates the manifest
// from the asset blobs. Asset bytes are pre-read into memory so
// the importer doesn't hold the *zip.Reader open across the
// transaction — matters for callers that pass the assets map
// through goroutines or layer further.
func splitImportZip(data []byte) (manifestJSON []byte, assets map[string][]byte, err error) {
	zr, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if zerr != nil {
		return nil, nil, badRequestf("not a valid zip archive")
	}
	if len(zr.File) > maxImportZipEntries {
		return nil, nil, badRequestf("archive has too many entries")
	}
	remaining := maxImportUncompressedBytes
	assets = map[string][]byte{}
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		// Reject path traversal — zip names can carry "../" segments
		// that would point at arbitrary locations on extraction. We
		// don't extract to disk, but the same name lands as a map
		// key the manifest references, so a crafted name could
		// shadow legitimate files. Reject anything that looks
		// non-flat.
		if strings.ContainsAny(zf.Name, `\`) || strings.Contains(zf.Name, "..") || strings.HasPrefix(zf.Name, "/") {
			return nil, nil, badRequestf("archive contains a non-flat path")
		}
		b, rerr := readZipFile(zf, &remaining)
		if rerr != nil {
			return nil, nil, badRequestf("read %s: %v", zf.Name, rerr)
		}
		if zf.Name == "adventure.json" {
			manifestJSON = b
		} else {
			assets[zf.Name] = b
		}
	}
	if manifestJSON == nil {
		return nil, nil, badRequestf("missing adventure.json in archive")
	}
	return manifestJSON, assets, nil
}

// importEnvelopeJSON is the shared core. The exported
// ImportEnvelopeJSON wraps the assets-less call (MCP); the
// multipart handler passes the zip-derived asset map.
//
// The adventure lands as a draft, its author the importing org (the
// original author kept as credit), unless publish: moving a whole org
// keeps its adventures as they were.
func importEnvelopeJSON(ctx context.Context, db *sql.DB, manifestJSON []byte, overrideSlug string, user auth.User, assets map[string][]byte, publish bool) (int64, string, string, error) {
	dec := json.NewDecoder(bytes.NewReader(manifestJSON))
	dec.DisallowUnknownFields()
	var env exportEnvelope
	if err := dec.Decode(&env); err != nil {
		return 0, "", "", badRequestf("manifest parse: %s", err.Error())
	}
	if env.Format != adventureExportFormat {
		return 0, "", "", badRequestf("unknown export format: %s", env.Format)
	}
	slug := strings.TrimSpace(overrideSlug)
	if slug == "" {
		slug = strings.TrimSpace(env.Adventure.Slug)
	}
	if !validSlug(slug) {
		return 0, "", "", badRequestf("slug may only contain a-z 0-9 and hyphens")
	}
	if env.Graph == nil && len(env.Adventure.Pages) > 0 {
		return 0, "", "", badRequestf("this export is from the classic editor, which is no longer supported")
	}
	if _, err := validateName(env.Adventure.Title, MaxNameLen); err != nil {
		return 0, "", "", badRequestf("title %s", err.Error())
	}
	org := callerOrgID(user)
	if !canAuthor(user, org) {
		return 0, "", "", forbiddenf("forbidden")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, "", "", fmt.Errorf("tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck
	if !publish && org.Valid {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM organizations WHERE id = $1`, org.Int64).Scan(&name); err != nil {
			return 0, "", "", fmt.Errorf("org name: %w", err)
		}
		env.Adventure.OriginalAuthor = importedCredit(env.Adventure, name)
		env.Adventure.Author = name
	}
	advID, err := importAdventureRow(ctx, tx, slug, env.Adventure, org, user.ID)
	if err != nil {
		return 0, "", "", conflictf("import: %s", err.Error())
	}
	if env.Adventure.Avatar != nil && env.Adventure.Avatar.File != "" {
		if b, ok := assets[env.Adventure.Avatar.File]; ok {
			// The avatar is served from the app origin, so an archive
			// mustn't be able to smuggle active content under an image
			// MIME. Prefer re-encoding through the upload normaliser
			// (rasterises SVG, strips any HTML/image polyglot). If the
			// bytes don't decode we keep them only when the declared type
			// is a raster image — inert under the server's nosniff header
			// — and refuse anything else (e.g. a broken SVG).
			avMIME, avBytes := env.Adventure.Avatar.MimeType, b
			if norm, normMIME, nerr := imageutil.NormalizeUpload(b, env.Adventure.Avatar.MimeType, imageutil.DefaultMaxDim); nerr == nil {
				avMIME, avBytes = normMIME, norm
			} else if !safeRasterMIME(env.Adventure.Avatar.MimeType) {
				return 0, "", "", badRequestf("adventure avatar: %s", nerr.Error())
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE adventures SET avatar_mime_type = $1, avatar_content = $2 WHERE id = $3`,
				avMIME, avBytes, advID); err != nil {
				return 0, "", "", fmt.Errorf("write avatar: %w", err)
			}
		}
	}
	var mediaIDs map[int64]int64
	if env.Graph != nil {
		if mediaIDs, err = importGraph(ctx, tx, advID, user.ID, env.Graph, env.GraphMedia, assets, publish); err != nil {
			return 0, "", "", err
		}
	}
	if err := importLook(ctx, tx, advID, env.Adventure, mediaIDs); err != nil {
		return 0, "", "", err
	}
	if err := tx.Commit(); err != nil {
		return 0, "", "", fmt.Errorf("commit: %w", err)
	}
	return advID, slug, env.Adventure.Title, nil
}

// importAdventureRow inserts the adventures row and returns the id.
// Slug uniqueness violations bubble up as a generic conflict — the
// caller can retry with ?slug=<other>.
func importAdventureRow(ctx context.Context, tx *sql.Tx, slug string, adv exportAdventureDTO, org sql.NullInt64, userID int64) (int64, error) {
	var orgArg any
	if org.Valid {
		orgArg = org.Int64
	}
	lang := strings.TrimSpace(adv.Language)
	if lang == "" {
		lang = "en"
	}
	if !validLanguageTag(lang) {
		return 0, errors.New("invalid language tag")
	}
	var startLat, startLng, startRadius any
	if adv.StartLat != nil {
		startLat = *adv.StartLat
	}
	if adv.StartLng != nil {
		startLng = *adv.StartLng
	}
	if r := adv.StartRadiusM; r != nil && *r >= MinStartRadiusM && *r <= MaxStartRadiusM {
		startRadius = *r
	}
	// A font or shape this instance does not know falls back to the default.
	known := func(v string, ok bool) string {
		if !ok {
			return ""
		}
		return v
	}
	_, fontOK := adventure.Fonts[adv.Font]
	_, headingOK := adventure.Fonts[adv.HeadingFont]
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO adventures(slug, title, description, author, original_author, intro_text, outro_text,
		                       accent_color, accent_secondary_color, background_color, text_color, submit_bg_color,
		                       language, strict_assets,
		                       start_lat, start_lng, start_label, start_radius_m,
		                       org_id, created_by_user_id, buyer_note, area, facts, access_note,
		                       font, heading_font, corners, cards, card_outline)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21,
		        $22, $23, $24, $25, $26, $27, $28, $29)
		RETURNING id
	`, slug, adv.Title, adv.Description, adv.Author, adv.OriginalAuthor, adv.IntroText, adv.OutroText,
		nullIfEmpty(adv.AccentColor), nullIfEmpty(adv.AccentSecondaryColor),
		nullIfEmpty(adv.BackgroundColor), nullIfEmpty(adv.TextColor), nullIfEmpty(adv.SubmitBgColor),
		lang, adv.StrictAssets,
		startLat, startLng, adv.StartLabel, startRadius,
		orgArg, userID, adv.BuyerNote, adv.Area, importFacts(adv.Facts), adv.AccessNote,
		known(adv.Font, fontOK), known(adv.HeadingFont, headingOK),
		known(adv.Corners, adventure.Corners[adv.Corners]), known(adv.Cards, adventure.Cards[adv.Cards]), adv.CardOutline).Scan(&id)
	return id, err
}

// importFacts is a bundle's facts as stored: none when it has none or
// they are out of bounds, as a hand-edited bundle's may be.
func importFacts(f *adventure.Facts) string {
	if f == nil || f.Validate() != nil {
		return "{}"
	}
	b, _ := json.Marshal(f)
	return string(b)
}

// importLook writes the adventure's backdrop and style, their media ids
// mapped to the files just imported; one the archive did not carry is
// dropped.
func importLook(ctx context.Context, tx *sql.Tx, advID int64, adv exportAdventureDTO, ids map[int64]int64) error {
	b, s := adv.Backdrop, adv.Style
	if b != nil && b.Kind == "picture" {
		if b.Media = ids[b.Media]; b.Media == 0 {
			b = nil
		}
	}
	if s != nil {
		s.SoundRight, s.SoundWrong, s.Cover = ids[s.SoundRight], ids[s.SoundWrong], ids[s.Cover]
	}
	var backdrop, style any
	if b != nil && b.Kind != "" {
		if err := b.Validate(); err != nil {
			return badRequestf("backdrop %s", err.Error())
		}
		j, _ := json.Marshal(b)
		backdrop = string(j)
	}
	if s != nil {
		if err := s.Validate(); err != nil {
			return badRequestf("style %s", err.Error())
		}
		if j, _ := json.Marshal(s); string(j) != "{}" {
			style = string(j)
		}
	}
	if backdrop == nil && style == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE adventures SET backdrop = $1, look_style = $2 WHERE id = $3`, backdrop, style, advID); err != nil {
		return fmt.Errorf("write look: %w", err)
	}
	return nil
}

// safeRasterMIME reports whether a MIME is a raster image type that is
// inert when served with X-Content-Type-Options: nosniff — i.e. a
// browser won't interpret its bytes as anything active even if they
// aren't a valid image. Used on import to decide whether undecodable
// bytes may be kept as-is (preserving a faithful round-trip) or must be
// refused. Deliberately excludes image/svg+xml, which renders as an
// active document.
func safeRasterMIME(m string) bool {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif":
		return true
	}
	return false
}

// importGraph stores the envelope's media as the new adventure's, points
// the graph at them, and saves it as the draft and publishes it. A graph
// that does not validate — an exported draft may not — stays a draft.
// It returns the archive's media ids mapped to the new ones.
func importGraph(ctx context.Context, tx *sql.Tx, advID, userID int64, env *graph.Envelope, media []exportGraphMedia, assets map[string][]byte, publish bool) (map[int64]int64, error) {
	if env.Format != graph.FormatV2 {
		return nil, badRequestf("unknown graph format: %s", env.Format)
	}
	g := &env.Graph
	g.Normalize()
	ids := make(map[int64]int64, len(media))
	for _, m := range media {
		switch m.Kind {
		case graph.MediaImage, graph.MediaAudio, graph.MediaVideo:
			if !strings.HasPrefix(m.MimeType, string(m.Kind)+"/") {
				return nil, badRequestf("graph media %q: mime type %q is not %s", m.File, m.MimeType, m.Kind)
			}
		case graph.MediaPDF:
			if m.MimeType != "application/pdf" {
				return nil, badRequestf("graph media %q: mime type %q is not a PDF", m.File, m.MimeType)
			}
		default:
			return nil, badRequestf("graph media %q has unknown kind %q", m.File, m.Kind)
		}
		b, ok := assets[m.File]
		if !ok {
			return nil, badRequestf("graph media %q missing from archive", m.File)
		}
		if m.Kind == graph.MediaPDF && http.DetectContentType(b) != "application/pdf" {
			return nil, badRequestf("graph media %q is not a PDF", m.File)
		}
		mime := m.MimeType
		if m.Kind == graph.MediaAudio || m.Kind == graph.MediaVideo {
			// Audio and video are stored verbatim, so their type comes from
			// the bytes, as an upload's does — never from the archive's
			// string, which could carry a second, active type
			// ("audio/mpeg,text/html") that /media/ would serve as is.
			sniffed := http.DetectContentType(b)
			if !strings.HasPrefix(sniffed, string(m.Kind)+"/") {
				return nil, badRequestf("graph media %q is not %s", m.File, m.Kind)
			}
			mime = sniffed
		}
		if m.Kind == graph.MediaImage {
			// Re-encode imported images so an archive can't smuggle an
			// HTML/SVG polyglot under an image MIME and have it served as
			// stored XSS from /media/. ShrinkKeepAlpha decodes raster
			// only; if it fails we keep the bytes only for a declared
			// raster type (inert under nosniff) and refuse svg+xml / other
			// active types.
			if shrunk, newMIME, serr := imageutil.ShrinkKeepAlpha(b, imageutil.DefaultMaxDim); serr == nil {
				b, mime = shrunk, newMIME
			} else if !safeRasterMIME(m.MimeType) {
				return nil, badRequestf("graph media %q: %s", m.File, serr.Error())
			} else {
				mime = strings.ToLower(strings.TrimSpace(m.MimeType))
			}
		}
		id, err := insertGraphMedia(ctx, tx, advID, userID, m.Kind, mime, b)
		if err != nil {
			return nil, fmt.Errorf("insert graph media %q: %w", m.File, err)
		}
		ids[m.ID] = id
	}
	// An archive from before items' files were exported (0.35) names them
	// without supplying them: those blocks wait for a file instead, as a
	// new one does, rather than the whole archive being refused.
	for i := range g.Items {
		for j := range g.Items[i].Blocks {
			if b := &g.Items[i].Blocks[j]; b.Media != 0 {
				if _, ok := ids[b.Media]; !ok {
					b.Media = 0
				}
			}
		}
	}
	// Every id must be one the archive supplied: an unmapped one could
	// happen to name a row just inserted, and show the wrong file.
	for _, id := range g.MediaIDs() {
		if _, ok := ids[id]; !ok && id != 0 {
			return nil, badRequestf("graph refers to media %d not in graph_media", id)
		}
	}
	remapGraphMedia(g, ids)
	if _, _, err := graphstore.SaveDraft(ctx, tx, advID, userID, g); err != nil {
		return nil, fmt.Errorf("save graph draft: %w", err)
	}
	if !publish {
		return ids, nil
	}
	var invalid *graphstore.InvalidError
	if _, _, err := graphstore.Publish(ctx, tx, advID, userID, g, ""); err != nil && !errors.As(err, &invalid) {
		return nil, fmt.Errorf("publish graph: %w", err)
	}
	return ids, nil
}

// importedCredit is who to credit as an import's original author: the
// first one an earlier import kept, else the manifest's author, unless
// that is the importing org itself.
func importedCredit(adv exportAdventureDTO, org string) string {
	if adv.OriginalAuthor != "" {
		return adv.OriginalAuthor
	}
	if strings.TrimSpace(adv.Author) == strings.TrimSpace(org) {
		return ""
	}
	return adv.Author
}

/* ---------------- Helpers ---------------- */

// errZipTooLarge is returned when an archive's entries decompress past
// the import's total size budget.
var errZipTooLarge = errors.New("archive expands beyond the allowed size")

// readZipFile decompresses one entry, charging its size against the
// shared *remaining budget (total decompressed bytes left for the whole
// archive). Entries whose declared size exceeds the budget are rejected
// before they are opened, and the read is capped at the budget so a
// lying header cannot get past it. A read shorter or longer than the
// declared size is an error rather than a silently truncated asset.
func readZipFile(zf *zip.File, remaining *int64) ([]byte, error) {
	if zf.UncompressedSize64 > uint64(*remaining) {
		return nil, errZipTooLarge
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, *remaining+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > *remaining {
		return nil, errZipTooLarge
	}
	if uint64(len(b)) != zf.UncompressedSize64 {
		return nil, errors.New("entry size does not match its header")
	}
	*remaining -= int64(len(b))
	return b, nil
}

func extForMime(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	switch m {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/svg+xml":
		return ".svg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/ogg":
		return ".ogg"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "audio/mp4", "audio/m4a":
		return ".m4a"
	}
	return ""
}

func sanitiseFilename(s string) string {
	out := strings.Builder{}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_':
			out.WriteRune(r)
		default:
			out.WriteRune('_')
		}
	}
	if out.Len() == 0 {
		return "adventure"
	}
	return out.String()
}

// noUnused keeps strconv referenced — dropped if a future edit
// brings it back. Detected lint warnings otherwise.
var _ = strconv.Itoa
