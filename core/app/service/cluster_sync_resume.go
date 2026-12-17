package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/shirou/gopsutil/v4/disk"
)

// Resumable file transfer for cluster sync.
//
// Download (source → master): each GET resumes from the bytes already on
// the master with a Range request, so a dropped connection costs only the
// bytes in flight instead of the whole file.
//
// Upload (master → target): the upload id is derived from the target, the
// destination and the file content, so a retried or re-sent transfer of the
// same file reuses the same id. The target agent keeps the partial file for
// a failed (not cancelled) transfer, and reports through
// /files/chunkupload/status which chunks it already holds; only the missing
// chunks are sent again. A user cancel still discards the partial file.

// syncFileTmpDir is the master's scratch directory for transferred files. It
// is on the install disk rather than /tmp (often a small tmpfs).
func syncFileTmpDir() string {
	base := global.CONF.Base.InstallDir
	if base == "" {
		base = "/opt"
	}
	dir := path.Join(base, "1panel/tmp/cluster-sync-file")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return os.TempDir()
	}
	return dir
}

// downloadNodeFileResumable downloads remotePath from a node into a master
// temp file, resuming after dropped connections.
func (s *ClusterSyncService) downloadNodeFileResumable(ctx context.Context, node model.ClusterNode, remotePath string, maxBytes int64, progress func(done, total int64)) (string, int64, error) {
	dir := syncFileTmpDir()
	tmp, err := os.CreateTemp(dir, "cluster-sync-*")
	if err != nil {
		return "", 0, err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	spaceChecked := false
	begin := func(size int64) error {
		if size > maxBytes {
			return fmt.Errorf("%w: file is %d bytes, over the %d-byte sync limit", errModelDownloadFatal, size, maxBytes)
		}
		if spaceChecked {
			return nil
		}
		spaceChecked = true
		if usage, uErr := disk.Usage(dir); uErr == nil && usage.Free < uint64(size)+256<<20 {
			return fmt.Errorf("%w: not enough free space on the master (%s): %d MB free, the file needs %d MB",
				errModelDownloadFatal, dir, usage.Free>>20, size>>20)
		}
		return nil
	}

	var offset int64
	total := int64(-1)
	failures := 0
	var lastErr error
	for {
		if ctx.Err() != nil {
			return "", 0, errSyncCancelled
		}
		if total >= 0 && offset >= total {
			break
		}
		if failures >= modelDownloadRetries {
			return "", 0, fmt.Errorf("giving up after %d attempts without progress: %v", failures, lastErr)
		}
		if failures > 0 {
			select {
			case <-ctx.Done():
				return "", 0, errSyncCancelled
			case <-time.After(time.Duration(failures) * 3 * time.Second):
			}
		}
		start, n, size, err := s.downloadSyncRange(ctx, node, remotePath, offset, tmp, maxBytes, begin, progress)
		if size >= 0 {
			total = size
		}
		offset = start + n
		if err != nil {
			if errors.Is(err, errSyncCancelled) || ctx.Err() != nil {
				return "", 0, errSyncCancelled
			}
			// Hard errors (missing file, auth, limits) will not get better.
			if errors.Is(err, errModelDownloadFatal) {
				return "", 0, err
			}
			lastErr = err
			if n > 0 {
				failures = 0
			} else {
				failures++
			}
			continue
		}
		if total < 0 {
			// Unknown size: a clean end of stream is the end of the file.
			break
		}
		if offset < total && n == 0 {
			failures++
			lastErr = fmt.Errorf("stream ended at %d of %d bytes", offset, total)
		}
	}
	if total >= 0 && offset > total {
		return "", 0, fmt.Errorf("received %d bytes, expected %d (the source file changed during the transfer)", offset, total)
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, err
	}
	ok = true
	return tmpPath, offset, nil
}

// downloadSyncRange performs one GET of remotePath from offset and writes the
// body into out. It returns where the written bytes start (0 when the server
// ignored the Range header and restarted the file), how many bytes were
// written and the full file size (-1 when unknown).
func (s *ClusterSyncService) downloadSyncRange(ctx context.Context, node model.ClusterNode, remotePath string, offset int64, out *os.File, maxBytes int64,
	begin func(size int64) error, progress func(done, total int64)) (int64, int64, int64, error) {
	attemptCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Idle watchdog: cancel the attempt when the body stalls.
	var mu sync.Mutex
	watchdog := time.AfterFunc(modelDownloadIdle, cancel)
	defer watchdog.Stop()
	touch := func() {
		mu.Lock()
		watchdog.Reset(modelDownloadIdle)
		mu.Unlock()
	}

	start := offset
	resp, err := s.openNodeDownload(attemptCtx, node, remotePath, offset)
	if err != nil {
		if ctx.Err() != nil {
			return start, 0, -1, errSyncCancelled
		}
		return start, 0, -1, err
	}
	defer resp.Body.Close()
	// The agent answers errors as a JSON envelope with HTTP 200 (bad API
	// key, sensitive path, missing file); never save that as file content.
	if isAgentErrorResponse(resp) {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var env remoteEnvelope
		if json.Unmarshal(raw, &env) == nil && strings.TrimSpace(env.Message) != "" {
			return start, 0, -1, fmt.Errorf("%w: source panel error: %s", errModelDownloadFatal, truncateErr(env.Message))
		}
		return start, 0, -1, fmt.Errorf("%w: source panel returned an unreadable download response", errModelDownloadFatal)
	}
	size := int64(-1)
	switch resp.StatusCode {
	case http.StatusPartialContent:
		size = contentRangeTotal(resp.Header.Get("Content-Range"))
	case http.StatusOK:
		if offset > 0 {
			start = 0
			if err := out.Truncate(0); err != nil {
				return start, 0, -1, err
			}
		}
		if resp.ContentLength >= 0 {
			size = resp.ContentLength
		}
	case http.StatusRequestedRangeNotSatisfiable:
		return start, 0, -1, fmt.Errorf("%w: the source file is smaller than expected (changed during the transfer?)", errModelDownloadFatal)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return start, 0, -1, fmt.Errorf("%w: source panel returned HTTP %d", errModelDownloadFatal, resp.StatusCode)
	default:
		return start, 0, -1, fmt.Errorf("source panel returned HTTP %d", resp.StatusCode)
	}
	if begin != nil && size >= 0 {
		if err := begin(size); err != nil {
			return start, 0, size, err
		}
	}
	buf := make([]byte, 1<<20)
	var written int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			touch()
			if start+written+int64(n) > maxBytes {
				return start, written, size, fmt.Errorf("%w: file is over the %d-byte sync limit", errModelDownloadFatal, maxBytes)
			}
			if _, werr := out.WriteAt(buf[:n], start+written); werr != nil {
				return start, written, size, fmt.Errorf("%w: write master temp file: %v", errModelDownloadFatal, werr)
			}
			written += int64(n)
			if progress != nil {
				reportTotal := size
				if reportTotal < 0 {
					reportTotal = 0
				}
				progress(start+written, reportTotal)
			}
		}
		if rerr == io.EOF {
			return start, written, size, nil
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return start, written, size, errSyncCancelled
			}
			return start, written, size, rerr
		}
	}
}

// contentRangeTotal reads the full size from "bytes 0-99/100" (-1 if unknown).
func contentRangeTotal(header string) int64 {
	idx := strings.LastIndex(header, "/")
	if idx < 0 {
		return -1
	}
	value := strings.TrimSpace(header[idx+1:])
	if value == "" || value == "*" {
		return -1
	}
	size, err := strconv.ParseInt(value, 10, 64)
	if err != nil || size < 0 {
		return -1
	}
	return size
}

// syncChunkStatus mirrors the agent's /files/chunkupload/status answer.
type syncChunkStatus struct {
	Parallel  bool   `json:"parallel"`
	Active    bool   `json:"active"`
	Completed bool   `json:"completed"`
	Cancelled bool   `json:"cancelled"`
	DstDir    string `json:"dstDir"`
	Filename  string `json:"filename"`
	FileSize  int64  `json:"fileSize"`
	Ranges    []struct {
		Offset int64 `json:"offset"`
		Length int64 `json:"length"`
	} `json:"ranges"`
}

// remoteChunkStatus asks the target which chunks of uploadID it holds. Older
// agents have no such endpoint and answer an error: resume is then skipped.
func (s *ClusterSyncService) remoteChunkStatus(node model.ClusterNode, uploadID string) (syncChunkStatus, error) {
	var status syncChunkStatus
	err := s.callNodeJSON(node, http.MethodPost, "/api/v2/files/chunkupload/status", map[string]interface{}{"key": uploadID}, &status, 15*time.Second)
	return status, err
}

// resumeUploadID derives a stable upload id from the target node, the
// destination and the file content: the same file sent again to the same
// place reuses the partial upload, a changed file never mixes with it.
func resumeUploadID(node model.ClusterNode, dir, fileName string, f *os.File, total int64) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, total)); err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s|%d|%s", node.ID, path.Clean(dir), fileName, total, hex.EncodeToString(h.Sum(nil)))))
	return "cluster-sync-r" + hex.EncodeToString(key[:])[:32], nil
}
