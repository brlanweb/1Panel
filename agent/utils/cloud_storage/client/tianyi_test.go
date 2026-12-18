package client

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/agent/utils/cloud_storage/client/cloud189"
)

// fakeDrive is an in-memory cloud189 drive keyed by folder ID.
type fakeDrive struct {
	nextID  int
	dirs    map[string]map[string]*fakeNode // folderID -> name -> node
	uploads []string                        // names passed to Upload, in order
	failAt  string                          // Upload of this name fails once
	corrupt string                          // Download of this name flips a byte once
}

type fakeNode struct {
	file cloud189.File
	data []byte
}

func newFakeDrive() *fakeDrive {
	return &fakeDrive{dirs: map[string]map[string]*fakeNode{cloud189.RootFolderID: {}}}
}

func (d *fakeDrive) id() string { d.nextID++; return fmt.Sprintf("id%d", d.nextID) }

func (d *fakeDrive) MkdirAll(_ context.Context, p string) (*cloud189.File, error) {
	cur := &cloud189.File{ID: cloud189.RootFolderID, Name: "/", IsDir: true}
	for _, seg := range strings.Split(strings.Trim(path.Clean("/"+p), "/"), "/") {
		if seg == "" {
			continue
		}
		n, ok := d.dirs[cur.ID][seg]
		if !ok {
			n = &fakeNode{file: cloud189.File{ID: d.id(), ParentID: cur.ID, Name: seg, IsDir: true}}
			d.dirs[cur.ID][seg] = n
			d.dirs[n.file.ID] = map[string]*fakeNode{}
		}
		if !n.file.IsDir {
			return nil, errors.New("not a dir")
		}
		f := n.file
		cur = &f
	}
	return cur, nil
}

func (d *fakeDrive) Stat(_ context.Context, p string) (*cloud189.File, error) {
	cur := &cloud189.File{ID: cloud189.RootFolderID, Name: "/", IsDir: true}
	for _, seg := range strings.Split(strings.Trim(path.Clean("/"+p), "/"), "/") {
		if seg == "" {
			continue
		}
		if !cur.IsDir {
			return nil, cloud189.ErrNotFound
		}
		n, ok := d.dirs[cur.ID][seg]
		if !ok {
			return nil, fmt.Errorf("%w: %s", cloud189.ErrNotFound, p)
		}
		f := n.file
		cur = &f
	}
	return cur, nil
}

func (d *fakeDrive) List(_ context.Context, folderID string) ([]cloud189.File, error) {
	var dirs, files []cloud189.File
	for _, n := range d.dirs[folderID] {
		if n.file.IsDir {
			dirs = append(dirs, n.file)
		} else {
			files = append(files, n.file)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return append(dirs, files...), nil
}

func (d *fakeDrive) Upload(_ context.Context, parentID, name string, r io.ReaderAt, size int64, _ *cloud189.UploadOptions) (*cloud189.File, error) {
	d.uploads = append(d.uploads, name)
	if d.failAt == name {
		d.failAt = ""
		return nil, errors.New("network down")
	}
	data := make([]byte, size)
	if _, err := r.ReadAt(data, 0); err != nil && err != io.EOF {
		return nil, err
	}
	sum := md5.Sum(data)
	f := cloud189.File{ID: d.id(), ParentID: parentID, Name: name, Size: size, MD5: strings.ToUpper(hex.EncodeToString(sum[:]))}
	d.dirs[parentID][name] = &fakeNode{file: f, data: data}
	return &f, nil
}

func (d *fakeDrive) find(fileID string) *fakeNode {
	for _, dir := range d.dirs {
		for _, n := range dir {
			if n.file.ID == fileID {
				return n
			}
		}
	}
	return nil
}

func (d *fakeDrive) Download(_ context.Context, fileID string, w io.Writer, _ int64) (int64, error) {
	n := d.find(fileID)
	if n == nil {
		return 0, cloud189.ErrNotFound
	}
	data := n.data
	if d.corrupt == n.file.Name {
		d.corrupt = ""
		data = append([]byte(nil), data...)
		data[0] ^= 0xff
	}
	c, err := w.Write(data)
	return int64(c), err
}

func (d *fakeDrive) Delete(_ context.Context, files ...*cloud189.File) error {
	for _, f := range files {
		delete(d.dirs[f.ParentID], f.Name)
	}
	return nil
}

func (d *fakeDrive) names(t *testing.T, dir string) []string {
	t.Helper()
	f, err := d.Stat(context.Background(), dir)
	if err != nil {
		t.Fatalf("stat %s: %v", dir, err)
	}
	items, _ := d.List(context.Background(), f.ID)
	var out []string
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func writeRandom(t *testing.T, size int) (string, []byte) {
	t.Helper()
	data := make([]byte, size)
	rand.New(rand.NewSource(int64(size))).Read(data)
	p := filepath.Join(t.TempDir(), "backup.tar.gz")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p, data
}

func TestTianYiSplitUploadDownloadRoundTrip(t *testing.T) {
	tianyiRetryDelay = time.Millisecond
	drive := newFakeDrive()
	c := &tianyiClient{api: drive, partSize: 1000}
	src, data := writeRandom(t, 2500)

	if ok, err := c.Upload(context.Background(), src, "1panel/system_snapshot/snap.tar.gz"); !ok || err != nil {
		t.Fatalf("upload: %v", err)
	}
	got := drive.names(t, "/1panel/system_snapshot")
	want := []string{"snap.tar.gz.001", "snap.tar.gz.002", "snap.tar.gz.003", "snap.tar.gz.c189parts"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("remote files = %v, want %v", got, want)
	}
	// The manifest must be written last so a half upload is never "complete".
	if last := drive.uploads[len(drive.uploads)-1]; last != "snap.tar.gz.c189parts" {
		t.Fatalf("last upload = %s, want manifest", last)
	}

	names, err := c.ListObjects("1panel/system_snapshot")
	if err != nil || strings.Join(names, ",") != "snap.tar.gz" {
		t.Fatalf("list = %v (%v), want [snap.tar.gz]", names, err)
	}
	if ok, _ := c.Exist("1panel/system_snapshot/snap.tar.gz"); !ok {
		t.Fatal("exist = false for a split file")
	}
	if size, err := c.Size("1panel/system_snapshot/snap.tar.gz"); err != nil || size != 2500 {
		t.Fatalf("size = %d (%v), want 2500", size, err)
	}

	// A corrupted part is detected by MD5 and re-downloaded.
	drive.corrupt = "snap.tar.gz.002"
	target := filepath.Join(t.TempDir(), "out.tar.gz")
	if ok, err := c.Download("1panel/system_snapshot/snap.tar.gz", target); !ok || err != nil {
		t.Fatalf("download: %v", err)
	}
	out, _ := os.ReadFile(target)
	if !bytes.Equal(out, data) {
		t.Fatal("downloaded data differs from source")
	}
	if _, err := os.Stat(target + ".part"); !os.IsNotExist(err) {
		t.Fatal("temporary .part file left behind")
	}

	if ok, err := c.Delete("1panel/system_snapshot/snap.tar.gz"); !ok || err != nil {
		t.Fatalf("delete: %v", err)
	}
	if left := drive.names(t, "/1panel/system_snapshot"); len(left) != 0 {
		t.Fatalf("files left after delete: %v", left)
	}
}

func TestTianYiResumeSkipsUploadedParts(t *testing.T) {
	drive := newFakeDrive()
	c := &tianyiClient{api: drive, partSize: 1000}
	src, _ := writeRandom(t, 3000)

	drive.failAt = "x.tar.gz.003"
	if _, err := c.Upload(context.Background(), src, "d/x.tar.gz"); err == nil {
		t.Fatal("expected the first upload to fail")
	}
	// Without a manifest the partial set is not listed as a complete file.
	if ok, _ := c.Exist("d/x.tar.gz"); ok {
		t.Fatal("partial upload must not look complete")
	}
	names, _ := c.ListObjects("d")
	for _, n := range names {
		if n == "x.tar.gz" {
			t.Fatal("partial upload listed as complete file")
		}
	}

	drive.uploads = nil
	if ok, err := c.Upload(context.Background(), src, "d/x.tar.gz"); !ok || err != nil {
		t.Fatalf("retry upload: %v", err)
	}
	if strings.Join(drive.uploads, ",") != "x.tar.gz.003,x.tar.gz.c189parts" {
		t.Fatalf("retry uploaded %v, want only the missing part and the manifest", drive.uploads)
	}
}

func TestTianYiSmallFileAndReplaceSplitSet(t *testing.T) {
	drive := newFakeDrive()
	c := &tianyiClient{api: drive, partSize: 1000}
	big, _ := writeRandom(t, 2500)
	if _, err := c.Upload(context.Background(), big, "d/f.tar.gz"); err != nil {
		t.Fatal(err)
	}
	small, smallData := writeRandom(t, 300)
	if _, err := c.Upload(context.Background(), small, "d/f.tar.gz"); err != nil {
		t.Fatal(err)
	}
	if got := drive.names(t, "/d"); strings.Join(got, ",") != "f.tar.gz" {
		t.Fatalf("remote files = %v, want only f.tar.gz", got)
	}
	target := filepath.Join(t.TempDir(), "o")
	if _, err := c.Download("d/f.tar.gz", target); err != nil {
		t.Fatal(err)
	}
	if out, _ := os.ReadFile(target); !bytes.Equal(out, smallData) {
		t.Fatal("downloaded data differs")
	}
}

func TestTianYiMissingFile(t *testing.T) {
	c := &tianyiClient{api: newFakeDrive(), partSize: 1000}
	if ok, err := c.Exist("nope/x"); ok || err != nil {
		t.Fatalf("exist = %v, %v", ok, err)
	}
	if names, err := c.ListObjects("nope"); err != nil || len(names) != 0 {
		t.Fatalf("list = %v, %v", names, err)
	}
	if _, err := c.Download("nope/x", filepath.Join(t.TempDir(), "o")); err == nil {
		t.Fatal("expected download of a missing file to fail")
	}
	if ok, err := c.Delete("nope/x"); !ok || err != nil {
		t.Fatalf("delete missing = %v, %v", ok, err)
	}
}

func TestTianYiPartSize(t *testing.T) {
	cases := []struct {
		in   interface{}
		want int64
		err  bool
	}{
		{nil, tianyiDefaultPartMB << 20, false},
		{"", tianyiDefaultPartMB << 20, false},
		{"0", 0, false},
		{float64(500), 500 << 20, false},
		{"99", 0, true},
		{"1.5", 0, true},
		{"-1", 0, true},
		{"abc", 0, true},
	}
	for _, tc := range cases {
		vars := map[string]interface{}{}
		if tc.in != nil {
			vars["part_size_mb"] = tc.in
		}
		got, err := tianyiPartSize(vars)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("part_size_mb=%v: got %d, %v", tc.in, got, err)
		}
	}

	// The split switch: off = whole-file upload, on / missing = 1.9 GB parts.
	for in, want := range map[interface{}]int64{
		false:   0,
		"false": 0,
		true:    tianyiDefaultPartMB << 20,
		"true":  tianyiDefaultPartMB << 20,
	} {
		got, err := tianyiPartSize(map[string]interface{}{"split": in, "part_size_mb": "500"})
		if want != 0 {
			want = 500 << 20 // part_size_mb still overrides when splitting
		}
		if err != nil || got != want {
			t.Errorf("split=%v: got %d, %v; want %d", in, got, err, want)
		}
	}
	if got, _ := tianyiPartSize(map[string]interface{}{"split": true}); got != tianyiDefaultPartMB<<20 {
		t.Errorf("split=true default part = %d", got)
	}
}

func TestExplainTianYiSecurityError(t *testing.T) {
	raw := &cloud189.APIError{Code: "InfoSecurityErrorCode", Msg: "file md5 is in black list,security check not pass"}
	err := explainTianYiError(raw)
	var se *tianyiSecurityError
	if !errors.As(err, &se) || !strings.Contains(err.Error(), "内容安全检查") {
		t.Fatalf("security error not explained: %v", err)
	}
	if !errors.Is(err, raw) {
		t.Fatal("original error must stay wrapped")
	}
	other := &cloud189.APIError{Code: "InvalidSessionKey"}
	if explainTianYiError(other) != other {
		t.Fatal("other errors must pass through unchanged")
	}
}

func TestTianYiNoSplitUploadsWholeFile(t *testing.T) {
	drive := newFakeDrive()
	partSize, _ := tianyiPartSize(map[string]interface{}{"split": false})
	c := &tianyiClient{api: drive, partSize: partSize}
	src, data := writeRandom(t, 5000)
	if _, err := c.Upload(context.Background(), src, "d/big.tar.gz"); err != nil {
		t.Fatal(err)
	}
	if got := drive.names(t, "/d"); strings.Join(got, ",") != "big.tar.gz" {
		t.Fatalf("remote files = %v, want a single whole file", got)
	}
	target := filepath.Join(t.TempDir(), "o")
	if _, err := c.Download("d/big.tar.gz", target); err != nil {
		t.Fatal(err)
	}
	if out, _ := os.ReadFile(target); !bytes.Equal(out, data) {
		t.Fatal("downloaded data differs")
	}
}

func TestTianYiSplitPartName(t *testing.T) {
	if b, i, ok := tianyiSplitPartName("a.tar.gz.012"); !ok || b != "a.tar.gz" || i != 11 {
		t.Fatalf("got %q %d %v", b, i, ok)
	}
	for _, n := range []string{"a.tar.gz", "a.12", "a.000", ".001", "a.0x1"} {
		if _, _, ok := tianyiSplitPartName(n); ok {
			t.Errorf("%q must not parse as a part", n)
		}
	}
}

func TestCaptchaRequiredError(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &cloud189.CaptchaRequiredError{Image: []byte("png")})
	img, ok := cloud189.IsCaptchaRequired(err)
	if !ok || string(img) != "png" || !errors.Is(err, cloud189.ErrCaptchaRequired) {
		t.Fatal("captcha error not detected through wrapping")
	}
}
