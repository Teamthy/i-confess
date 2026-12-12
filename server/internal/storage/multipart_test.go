package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

func newLocalMP(t *testing.T) *LocalStorage {
	t.Helper()
	s, err := NewLocalStorage(&StorageConfig{LocalRootPath: t.TempDir(), SigningSecret: "test-secret"})
	if err != nil {
		t.Fatal(err)
	}
	return s.(*LocalStorage)
}

func putPart(t *testing.T, h http.Handler, u string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPut, u, bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLocalMultipartRoundTrip(t *testing.T) {
	l := newLocalMP(t)
	ctx := context.Background()
	key := "media/audio/upl_1/original.wav"
	id, err := l.CreateMultipartUpload(ctx, key, "audio/wav", map[string]string{"purpose": "audio"})
	if err != nil {
		t.Fatal(err)
	}
	h := l.UploadHandler()
	chunks := [][]byte{bytes.Repeat([]byte("a"), 1000), bytes.Repeat([]byte("b"), 10)}
	parts := make([]CompletedPart, 0, 2)
	// Send the parts out of order: storage must join them by number.
	for _, n := range []int{2, 1} {
		u, err := l.PresignUploadPart(ctx, key, id, n, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		w := putPart(t, h, u, chunks[n-1])
		if w.Code != 200 || w.Header().Get("ETag") == "" {
			t.Fatalf("part %d: %d %s", n, w.Code, w.Body.String())
		}
		parts = append(parts, CompletedPart{Number: n, ETag: w.Header().Get("ETag")})
	}
	listed, err := l.ListParts(ctx, key, id)
	if err != nil || len(listed) != 2 || listed[0].Number != 1 || listed[0].Size != 1000 {
		t.Fatalf("list: %v %+v", err, listed)
	}
	if err := l.CompleteMultipartUpload(ctx, key, id, parts); err != nil {
		t.Fatal(err)
	}
	rc, err := l.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, append(chunks[0], chunks[1]...)) {
		t.Fatalf("joined %d bytes", len(got))
	}
	if keys, _ := l.List(ctx, ""); len(keys) != 1 || keys[0] != key {
		t.Fatalf("List exposes multipart scratch files: %v", keys)
	}
}

func TestLocalPartURLsAreBoundToUploadPartAndExpiry(t *testing.T) {
	l := newLocalMP(t)
	ctx := context.Background()
	key := "media/images/upl_2/original.png"
	id, _ := l.CreateMultipartUpload(ctx, key, "image/png", nil)
	u, _ := l.PresignUploadPart(ctx, key, id, 1, time.Minute)
	h := l.UploadHandler()

	other := strings.Replace(u, "/1?", "/2?", 1) // same signature, another part
	if w := putPart(t, h, other, []byte("x")); w.Code != http.StatusForbidden {
		t.Fatalf("signature reused for another part: %d", w.Code)
	}
	l.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	if w := putPart(t, h, u, []byte("x")); w.Code != http.StatusForbidden {
		t.Fatalf("expired URL accepted: %d", w.Code)
	}
	l.SetClock(time.Now)
	if _, err := l.PresignUploadPart(ctx, "media/images/other/original.png", id, 1, time.Minute); err == nil {
		t.Fatal("signed a part for a key the upload is not for")
	}
	if _, err := l.CreateMultipartUpload(ctx, "../escape", "", nil); err == nil {
		t.Fatal("accepted a key outside the namespaces")
	}
}

func TestLocalCompleteRefusesGapsAndWrongETags(t *testing.T) {
	l := newLocalMP(t)
	ctx := context.Background()
	key := "media/audio/upl_3/original.mp3"
	id, _ := l.CreateMultipartUpload(ctx, key, "", nil)
	u, _ := l.PresignUploadPart(ctx, key, id, 1, time.Minute)
	etag := putPart(t, l.UploadHandler(), u, []byte("abc")).Header().Get("ETag")
	if err := l.CompleteMultipartUpload(ctx, key, id, []CompletedPart{{Number: 1, ETag: etag}, {Number: 3, ETag: etag}}); err == nil {
		t.Fatal("completed with a gap")
	}
	if err := l.CompleteMultipartUpload(ctx, key, id, []CompletedPart{{Number: 1, ETag: `"deadbeef"`}}); err == nil {
		t.Fatal("completed with a wrong ETag")
	}
	if err := l.AbortMultipartUpload(ctx, key, id); err != nil {
		t.Fatal(err)
	}
	dir, _ := l.multipartDir(id)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("abort left parts behind")
	}
	if _, err := os.Stat(filepath.Join(l.rootPath, key)); !os.IsNotExist(err) {
		t.Fatal("a failed completion wrote the object")
	}
}

// The browser PUTs a part with no SDK checksum header. A presigned URL that
// demands one (the SDK default since early 2025) is refused by R2 and S3, so
// the URL must carry only the signature and the multipart parameters.
func TestPresignedPartURLNeedsNoChecksumHeader(t *testing.T) {
	client := s3.New(s3.Options{Region: "auto", BaseEndpoint: aws.String("https://acct.r2.cloudflarestorage.com"), UsePathStyle: true,
		Credentials: aws.NewCredentialsCache(staticCreds{})})
	s := &S3Storage{client: client, presigner: s3.NewPresignClient(client), partPresigner: s3.NewPresignClient(client), bucket: "iconfess-media"}
	raw, err := s.PresignUploadPart(context.Background(), "media/audio/u/original.wav", "UPLOAD-ID", 7, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	if u.Host != "acct.r2.cloudflarestorage.com" || !strings.HasPrefix(u.Path, "/iconfess-media/media/audio/u/original.wav") {
		t.Fatalf("url %s", raw)
	}
	if q.Get("partNumber") != "7" || q.Get("uploadId") != "UPLOAD-ID" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Expires") != "1800" {
		t.Fatalf("query %v", q)
	}
	for k := range q {
		if strings.Contains(strings.ToLower(k), "checksum") {
			t.Fatalf("presigned part URL demands a checksum (%s): browsers cannot send it", k)
		}
	}
	if sh := q.Get("X-Amz-SignedHeaders"); sh != "host" {
		t.Fatalf("signed headers %q: the browser would have to send extra headers", sh)
	}
}

type staticCreds struct{}

func (staticCreds) Retrieve(context.Context) (aws.Credentials, error) {
	return aws.Credentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "secret"}, nil
}

type fakeMultipart struct {
	fakeAPI
	completed []s3types.CompletedPart
	aborted   bool
	created   *s3.CreateMultipartUploadInput
}

func (f *fakeMultipart) CreateMultipartUpload(_ context.Context, in *s3.CreateMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	f.created = in
	return &s3.CreateMultipartUploadOutput{UploadId: aws.String("u-1")}, nil
}
func (f *fakeMultipart) CompleteMultipartUpload(_ context.Context, in *s3.CompleteMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	f.completed = in.MultipartUpload.Parts
	return &s3.CompleteMultipartUploadOutput{}, nil
}
func (f *fakeMultipart) AbortMultipartUpload(context.Context, *s3.AbortMultipartUploadInput, ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	f.aborted = true
	return &s3.AbortMultipartUploadOutput{}, nil
}
func (f *fakeMultipart) ListParts(context.Context, *s3.ListPartsInput, ...func(*s3.Options)) (*s3.ListPartsOutput, error) {
	return &s3.ListPartsOutput{Parts: []s3types.Part{{PartNumber: aws.Int32(1), ETag: aws.String(`"e1"`), Size: aws.Int64(5)}}}, nil
}

func TestS3MultipartLifecycle(t *testing.T) {
	f := &fakeMultipart{}
	s := &S3Storage{client: f, bucket: "b"}
	ctx := context.Background()
	key := "voice-private/voices/v/uploads/u/original.wav"
	id, err := s.CreateMultipartUpload(ctx, key, "audio/wav", nil)
	if err != nil || id != "u-1" {
		t.Fatalf("create %v %q", err, id)
	}
	if aws.ToString(f.created.CacheControl) != "private, no-store" || aws.ToString(f.created.ContentType) != "audio/wav" {
		t.Fatalf("private source media must not be cacheable: %+v", f.created)
	}
	if parts, err := s.ListParts(ctx, key, id); err != nil || len(parts) != 1 || parts[0].Size != 5 {
		t.Fatalf("list %v %+v", err, parts)
	}
	if err := s.CompleteMultipartUpload(ctx, key, id, []CompletedPart{{Number: 2, ETag: "b"}, {Number: 1, ETag: "a"}}); err != nil {
		t.Fatal(err)
	}
	if len(f.completed) != 2 || aws.ToInt32(f.completed[0].PartNumber) != 1 {
		t.Fatalf("parts not sorted: %+v", f.completed)
	}
	if err := s.CompleteMultipartUpload(ctx, key, id, []CompletedPart{{Number: 2, ETag: "b"}}); err == nil {
		t.Fatal("completed without part 1")
	}
	if err := s.AbortMultipartUpload(ctx, key, id); err != nil || !f.aborted {
		t.Fatal("abort")
	}
	if !strings.HasPrefix(s.DirectMode(), "direct") {
		t.Fatal("S3 uploads go direct")
	}
}
