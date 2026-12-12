package storage

import (
	"context"
	"crypto/md5" //nolint:gosec // MD5 is the S3 ETag format for a part, not a security control
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/google/uuid"
)

// Direct uploads.
//
// Media is uploaded by the browser straight to object storage in parts, each
// part to its own short-lived signed URL. The API never holds the bytes: it
// starts the multipart upload, signs part URLs, and completes the upload when
// the client reports the parts it sent. A dropped connection costs one part,
// not the whole file, and an upload can resume from the parts storage already
// has.
//
// S3 and Cloudflare R2 implement this natively. Local storage (development and
// the Render preview) implements the same contract with signed part URLs that
// point at the API's own /media/_uploads/ handler, so the browser code is the
// same in every environment.

// MinPartSize is S3's lower bound for every part except the last.
const MinPartSize = 5 << 20

// MaxParts is S3's upper bound on parts per upload.
const MaxParts = 10000

// CompletedPart is one part as the client uploaded it.
type CompletedPart struct {
	Number int    `json:"number"`
	ETag   string `json:"etag"`
	Size   int64  `json:"size,omitempty"`
}

// MultipartStore is implemented by providers that accept direct multipart
// uploads.
type MultipartStore interface {
	CreateMultipartUpload(ctx context.Context, key, contentType string, metadata map[string]string) (uploadID string, err error)
	PresignUploadPart(ctx context.Context, key, uploadID string, part int, ttl time.Duration) (string, error)
	ListParts(ctx context.Context, key, uploadID string) ([]CompletedPart, error)
	CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []CompletedPart) error
	AbortMultipartUpload(ctx context.Context, key, uploadID string) error
	// DirectMode names how the browser reaches storage: "direct" (signed URLs
	// on the bucket's own origin) or "api" (signed URLs on this API).
	DirectMode() string
}

// Opener streams an object instead of loading it into memory. Media files run
// to gigabytes and the API runs on small instances.
type Opener interface {
	Open(ctx context.Context, key string) (io.ReadCloser, error)
}

// AsMultipart returns the provider's multipart interface, if it has one.
func AsMultipart(s ObjectStorage) (MultipartStore, bool) {
	m, ok := s.(MultipartStore)
	return m, ok
}

// AsOpener returns the provider's streaming reader, if it has one.
func AsOpener(s ObjectStorage) (Opener, bool) {
	o, ok := s.(Opener)
	return o, ok
}

func validatePart(part int) error {
	if part < 1 || part > MaxParts {
		return fmt.Errorf("part number %d is outside 1..%d", part, MaxParts)
	}
	return nil
}

// sortParts orders parts and rejects gaps or duplicates: an upload completed
// with a missing part would store a file with a hole in it.
func sortParts(parts []CompletedPart) ([]CompletedPart, error) {
	if len(parts) == 0 {
		return nil, errors.New("no parts")
	}
	out := append([]CompletedPart(nil), parts...)
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	for i, p := range out {
		if p.Number != i+1 {
			return nil, fmt.Errorf("parts must be numbered 1..%d without gaps (found %d at position %d)", len(out), p.Number, i+1)
		}
		if strings.TrimSpace(p.ETag) == "" {
			return nil, fmt.Errorf("part %d has no ETag", p.Number)
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- S3 / R2

// s3MultipartAPI is the part of the S3 client used for multipart uploads.
// Separate from S3API so the existing fakes keep compiling.
type s3MultipartAPI interface {
	CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
	ListParts(ctx context.Context, params *s3.ListPartsInput, optFns ...func(*s3.Options)) (*s3.ListPartsOutput, error)
}

type s3PartPresigner interface {
	PresignUploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

func (s *S3Storage) multipart() (s3MultipartAPI, error) {
	m, ok := s.client.(s3MultipartAPI)
	if !ok {
		return nil, errors.New("this S3 client does not support multipart uploads")
	}
	return m, nil
}

// DirectMode implements MultipartStore.
func (s *S3Storage) DirectMode() string { return "direct" }

// CreateMultipartUpload implements MultipartStore.
func (s *S3Storage) CreateMultipartUpload(ctx context.Context, key, contentType string, metadata map[string]string) (string, error) {
	if !ValidKey(key) {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: errors.New("invalid storage key")}
	}
	m, err := s.multipart()
	if err != nil {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: err}
	}
	if contentType == "" {
		contentType = contentTypeForKey(key)
	}
	cacheControl := "public, max-age=31536000, immutable"
	if noStoreMedia(key) {
		cacheControl = "private, no-store"
	}
	in := &s3.CreateMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key),
		ContentType: aws.String(contentType), CacheControl: aws.String(cacheControl)}
	if len(metadata) > 0 {
		in.Metadata = metadata
	}
	out, err := m.CreateMultipartUpload(ctx, in, whenRequiredChecksums)
	if err != nil {
		return "", s3Error("multipart_create", key, err)
	}
	if out.UploadId == nil || *out.UploadId == "" {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: errors.New("storage returned no upload id")}
	}
	return *out.UploadId, nil
}

// PresignUploadPart implements MultipartStore.
func (s *S3Storage) PresignUploadPart(ctx context.Context, key, uploadID string, part int, ttl time.Duration) (string, error) {
	if !ValidKey(key) {
		return "", &StorageError{Op: "multipart_sign", Key: key, Err: errors.New("invalid storage key")}
	}
	if err := validatePart(part); err != nil {
		return "", &StorageError{Op: "multipart_sign", Key: key, Err: err}
	}
	if s.partPresigner == nil {
		return "", &StorageError{Op: "multipart_sign", Key: key, Err: errors.New("part signing is not configured")}
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	req, err := s.partPresigner.PresignUploadPart(ctx, &s3.UploadPartInput{Bucket: aws.String(s.bucket), Key: aws.String(key),
		UploadId: aws.String(uploadID), PartNumber: aws.Int32(int32(part))}, func(o *s3.PresignOptions) { //nolint:gosec // bounded by validatePart
		o.Expires = ttl
		// A browser PUT carries no SDK checksum header. With the SDK's default
		// (checksums "when supported") the signed URL would demand one and
		// every part would be refused, on R2 as on S3.
		o.ClientOptions = append(o.ClientOptions, whenRequiredChecksums)
	})
	if err != nil {
		return "", s3Error("multipart_sign", key, err)
	}
	return req.URL, nil
}

func whenRequiredChecksums(o *s3.Options) {
	o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
}

// ListParts implements MultipartStore.
func (s *S3Storage) ListParts(ctx context.Context, key, uploadID string) ([]CompletedPart, error) {
	m, err := s.multipart()
	if err != nil {
		return nil, &StorageError{Op: "multipart_list", Key: key, Err: err}
	}
	var out []CompletedPart
	var marker *string
	for {
		res, err := m.ListParts(ctx, &s3.ListPartsInput{Bucket: aws.String(s.bucket), Key: aws.String(key),
			UploadId: aws.String(uploadID), PartNumberMarker: marker}, whenRequiredChecksums)
		if err != nil {
			return nil, s3Error("multipart_list", key, err)
		}
		for _, p := range res.Parts {
			cp := CompletedPart{Number: int(aws.ToInt32(p.PartNumber)), ETag: aws.ToString(p.ETag)}
			if p.Size != nil {
				cp.Size = *p.Size
			}
			out = append(out, cp)
		}
		if res.IsTruncated == nil || !*res.IsTruncated || res.NextPartNumberMarker == nil {
			return out, nil
		}
		marker = res.NextPartNumberMarker
	}
}

// CompleteMultipartUpload implements MultipartStore.
func (s *S3Storage) CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []CompletedPart) error {
	m, err := s.multipart()
	if err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err}
	}
	sorted, err := sortParts(parts)
	if err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err}
	}
	cps := make([]s3types.CompletedPart, 0, len(sorted))
	for _, p := range sorted {
		cps = append(cps, s3types.CompletedPart{PartNumber: aws.Int32(int32(p.Number)), ETag: aws.String(p.ETag)}) //nolint:gosec // bounded by MaxParts
	}
	if _, err := m.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key),
		UploadId: aws.String(uploadID), MultipartUpload: &s3types.CompletedMultipartUpload{Parts: cps}}, whenRequiredChecksums); err != nil {
		return s3Error("multipart_complete", key, err)
	}
	return nil
}

// AbortMultipartUpload implements MultipartStore.
func (s *S3Storage) AbortMultipartUpload(ctx context.Context, key, uploadID string) error {
	m, err := s.multipart()
	if err != nil {
		return &StorageError{Op: "multipart_abort", Key: key, Err: err}
	}
	if _, err := m.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key),
		UploadId: aws.String(uploadID)}, whenRequiredChecksums); err != nil {
		if isNotFoundErr(err) || strings.Contains(err.Error(), "NoSuchUpload") {
			return nil
		}
		return s3Error("multipart_abort", key, err)
	}
	return nil
}

// Open implements Opener.
func (s *S3Storage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, s3Error("open", key, err)
	}
	return out.Body, nil
}

// ---------------------------------------------------------------- local

// LocalUploadPrefix is the URL path local part uploads are sent to. The web
// app proxies /media/* to the API, so the browser can reach it same-origin.
const LocalUploadPrefix = "/media/_uploads"

// localMaxPart bounds one part body on the local handler.
const localMaxPart = 64 << 20

var localUploadID = regexp.MustCompile(`^lmu_[0-9a-f-]{36}$`)

type localManifest struct {
	Key         string            `json:"key"`
	ContentType string            `json:"contentType"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

func (l *LocalStorage) multipartDir(uploadID string) (string, error) {
	if !localUploadID.MatchString(uploadID) {
		return "", errors.New("invalid upload id")
	}
	root, err := filepath.Abs(l.rootPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".multipart", uploadID), nil
}

func (l *LocalStorage) manifest(uploadID string) (*localManifest, string, error) {
	dir, err := l.multipartDir(uploadID)
	if err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, "", fmt.Errorf("upload %s not found", uploadID)
	}
	var m localManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, "", err
	}
	return &m, dir, nil
}

// DirectMode implements MultipartStore.
func (l *LocalStorage) DirectMode() string { return "api" }

// CreateMultipartUpload implements MultipartStore.
func (l *LocalStorage) CreateMultipartUpload(_ context.Context, key, contentType string, metadata map[string]string) (string, error) {
	if _, err := l.path(key); err != nil {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: err}
	}
	id := "lmu_" + uuid.NewString()
	dir, err := l.multipartDir(id)
	if err != nil {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: err}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: err, Retryable: true}
	}
	b, _ := json.Marshal(localManifest{Key: key, ContentType: contentType, Metadata: metadata}) //nolint:errchkjson // plain strings
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644); err != nil {
		return "", &StorageError{Op: "multipart_create", Key: key, Err: err, Retryable: true}
	}
	return id, nil
}

func localPartSubject(uploadID string, part int) string {
	return "upload:" + uploadID + ":" + strconv.Itoa(part)
}

// PresignUploadPart implements MultipartStore. The URL is relative to the
// site, like local playback URLs.
func (l *LocalStorage) PresignUploadPart(_ context.Context, key, uploadID string, part int, ttl time.Duration) (string, error) {
	if err := validatePart(part); err != nil {
		return "", &StorageError{Op: "multipart_sign", Key: key, Err: err}
	}
	m, _, err := l.manifest(uploadID)
	if err != nil || m.Key != key {
		return "", &StorageError{Op: "multipart_sign", Key: key, Err: errors.New("upload does not match key")}
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	exp := l.clock().Add(ttl).Unix()
	sig := Sign(l.secret, localPartSubject(uploadID, part), exp)
	return fmt.Sprintf("%s/%s/%d?%s=%d&%s=%s", LocalUploadPrefix, uploadID, part, ParamExpires, exp, ParamSignature, sig), nil
}

func partFile(dir string, n int) string { return filepath.Join(dir, fmt.Sprintf("%05d.part", n)) }

// ListParts implements MultipartStore.
func (l *LocalStorage) ListParts(_ context.Context, key, uploadID string) ([]CompletedPart, error) {
	m, dir, err := l.manifest(uploadID)
	if err != nil || m.Key != key {
		return nil, &StorageError{Op: "multipart_list", Key: key, Err: errors.New("upload not found")}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &StorageError{Op: "multipart_list", Key: key, Err: err}
	}
	var out []CompletedPart
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".part") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(name, ".part"))
		if err != nil {
			continue
		}
		etag, _ := os.ReadFile(partFile(dir, n) + ".etag")
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, CompletedPart{Number: n, ETag: string(etag), Size: fi.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}

// CompleteMultipartUpload implements MultipartStore: the parts are joined in
// order into the object, after each ETag is checked against what was stored.
func (l *LocalStorage) CompleteMultipartUpload(_ context.Context, key, uploadID string, parts []CompletedPart) error {
	m, dir, err := l.manifest(uploadID)
	if err != nil || m.Key != key {
		return &StorageError{Op: "multipart_complete", Key: key, Err: errors.New("upload not found")}
	}
	sorted, err := sortParts(parts)
	if err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err}
	}
	dst, err := l.path(key)
	if err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err, Retryable: true}
	}
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err, Retryable: true}
	}
	fail := func(e error) error {
		_ = out.Close()
		_ = os.Remove(tmp)
		return &StorageError{Op: "multipart_complete", Key: key, Err: e}
	}
	for _, p := range sorted {
		etag, err := os.ReadFile(partFile(dir, p.Number) + ".etag")
		if err != nil {
			return fail(fmt.Errorf("part %d was never uploaded", p.Number))
		}
		if strings.Trim(string(etag), `"`) != strings.Trim(p.ETag, `"`) {
			return fail(fmt.Errorf("part %d ETag does not match the stored part", p.Number))
		}
		f, err := os.Open(partFile(dir, p.Number))
		if err != nil {
			return fail(err)
		}
		_, cerr := io.Copy(out, f)
		_ = f.Close()
		if cerr != nil {
			return fail(cerr)
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return &StorageError{Op: "multipart_complete", Key: key, Err: err, Retryable: true}
	}
	if err := os.Rename(tmp, dst); err != nil {
		return &StorageError{Op: "multipart_complete", Key: key, Err: err, Retryable: true}
	}
	if len(m.Metadata) > 0 {
		if b, err := json.Marshal(m.Metadata); err == nil {
			_ = os.WriteFile(dst+".meta.json", b, 0o644)
		}
	}
	return os.RemoveAll(dir)
}

// AbortMultipartUpload implements MultipartStore.
func (l *LocalStorage) AbortMultipartUpload(_ context.Context, _ string, uploadID string) error {
	dir, err := l.multipartDir(uploadID)
	if err != nil {
		return nil //nolint:nilerr // nothing to abort for an id this store never issued
	}
	return os.RemoveAll(dir)
}

// Open implements Opener.
func (l *LocalStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.path(key)
	if err != nil {
		return nil, &StorageError{Op: "open", Key: key, Err: err}
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, &StorageError{Op: "open", Key: key, Err: err}
	}
	return f, nil
}

// UploadHandler accepts signed part PUTs for local multipart uploads. It
// stands in for the bucket's own endpoint, with the same rules: the URL must
// be signed for exactly this upload and part, and unexpired.
func (l *LocalStorage) UploadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPut {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, LocalUploadPrefix), "/")
		id, partStr, ok := strings.Cut(rest, "/")
		part, err := strconv.Atoi(partStr)
		if !ok || err != nil || validatePart(part) != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		exp, sig, err := ParseSignedQuery(r.URL.Query())
		if err == nil {
			err = Verify(l.secret, localPartSubject(id, part), sig, exp, l.clock())
		}
		if err != nil {
			http.Error(w, "forbidden: "+err.Error(), http.StatusForbidden)
			return
		}
		_, dir, err := l.manifest(id)
		if err != nil {
			http.Error(w, "upload not found", http.StatusNotFound)
			return
		}
		body := http.MaxBytesReader(w, r.Body, localMaxPart)
		tmp, err := os.CreateTemp(dir, "part-*")
		if err != nil {
			http.Error(w, "could not store part", http.StatusInternalServerError)
			return
		}
		h := md5.New() //nolint:gosec // S3-compatible ETag
		_, cerr := io.Copy(io.MultiWriter(tmp, h), body)
		closeErr := tmp.Close()
		if cerr != nil || closeErr != nil {
			_ = os.Remove(tmp.Name())
			http.Error(w, "part upload interrupted", http.StatusBadRequest)
			return
		}
		etag := `"` + hex.EncodeToString(h.Sum(nil)) + `"`
		if err := os.Rename(tmp.Name(), partFile(dir, part)); err != nil {
			http.Error(w, "could not store part", http.StatusInternalServerError)
			return
		}
		_ = os.WriteFile(partFile(dir, part)+".etag", []byte(etag), 0o644)
		w.Header().Set("ETag", etag)
		w.Header().Set("Access-Control-Expose-Headers", "ETag")
		w.WriteHeader(http.StatusOK)
	})
}
