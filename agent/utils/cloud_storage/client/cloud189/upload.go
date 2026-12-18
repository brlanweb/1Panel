package cloud189

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// UploadOptions 上传选项。
type UploadOptions struct {
	// Overwrite 为 true 时覆盖同名文件，否则由云盘自动重命名。
	Overwrite bool
	// Progress 可选，每上传完一个分片回调一次。
	Progress func(uploaded, total int64)
	// HashProgress 可选，计算 MD5 期间回调（大文件校验可能耗时数分钟）。
	HashProgress func(hashed, total int64)
}

const (
	partAttempts = 5
	// partMinRate 单个分片 PUT 的最低吞吐估算（字节/秒），用于推导单片超时，
	// 防止网络假死时一个分片无限期挂起。
	partMinRate    = 16 * 1024
	partMinTimeout = 2 * time.Minute
)

// UploadFile 把本地文件上传到云盘目录 remoteDir（不存在会自动创建）。
// 会先计算 MD5 尝试秒传；云端不存在时再分片上传。
func (c *Client) UploadFile(ctx context.Context, localPath, remoteDir string, opt *UploadOptions) (*File, error) {
	dir, err := c.MkdirAll(ctx, remoteDir)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return c.Upload(ctx, dir.ID, filepath.Base(localPath), f, st.Size(), opt)
}

// Upload 上传数据到 parentID 目录。r 需支持随机读（*os.File、bytes.Reader 等）。
func (c *Client) Upload(ctx context.Context, parentID, name string, r io.ReaderAt, size int64, opt *UploadOptions) (*File, error) {
	if opt == nil {
		opt = &UploadOptions{}
	}
	sliceSize := c.cfg.SliceSize
	if size <= 0 {
		sliceSize = 0
	}

	// 1. 预先计算整体 MD5 和每个分片的 MD5
	fileMD5, partMD5s, err := hashParts(ctx, r, size, sliceSize, opt.HashProgress)
	if err != nil {
		return nil, err
	}
	sliceMD5 := fileMD5
	if len(partMD5s) > 1 {
		hexes := make([]string, len(partMD5s))
		for i, p := range partMD5s {
			hexes[i] = strings.ToUpper(hex.EncodeToString(p))
		}
		sliceMD5 = md5HexUpper([]byte(strings.Join(hexes, "\n")))
	}
	if sliceSize == 0 {
		sliceSize = 10 * 1024 * 1024
	}

	// 2. 初始化上传
	init := orderedValues{
		{"parentFolderId", parentID},
		{"fileName", url.QueryEscape(name)},
		{"fileSize", fmt.Sprint(size)},
		{"sliceSize", fmt.Sprint(sliceSize)},
		{"fileMd5", fileMD5},
		{"sliceMd5", sliceMD5},
	}
	var ir struct {
		Data struct {
			UploadType     int    `json:"uploadType"`
			UploadHost     string `json:"uploadHost"`
			UploadFileID   string `json:"uploadFileId"`
			FileDataExists int    `json:"fileDataExists"`
		} `json:"data"`
	}
	if err := c.uploadCall(ctx, "/person/initMultiUpload", init, &ir); err != nil {
		return nil, fmt.Errorf("初始化上传: %w", err)
	}
	uploadID := ir.Data.UploadFileID
	if uploadID == "" {
		return nil, errors.New("cloud189: initMultiUpload 未返回 uploadFileId")
	}

	// 3. 云端没有相同数据时才真正传分片（否则秒传）
	if ir.Data.FileDataExists != 1 {
		var done int64
		for i, pm := range partMD5s {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			off := int64(i) * sliceSize
			n := min(sliceSize, size-off)
			if err := c.uploadPart(ctx, uploadID, i+1, pm, io.NewSectionReader(r, off, n)); err != nil {
				return nil, fmt.Errorf("上传分片 %d/%d: %w", i+1, len(partMD5s), err)
			}
			done += n
			if opt.Progress != nil {
				opt.Progress(done, size)
			}
		}
	} else if opt.Progress != nil {
		opt.Progress(size, size)
	}

	// 4. 提交
	opType := "1"
	if opt.Overwrite {
		opType = "3"
	}
	commit := orderedValues{
		{"uploadFileId", uploadID},
		{"fileMd5", fileMD5},
		{"sliceMd5", sliceMD5},
		{"lazyCheck", "1"},
		{"isLog", "0"},
		{"opertype", opType},
	}
	var cr struct {
		File struct {
			UserFileID flexID `json:"userFileId"`
			FileName   string `json:"fileName"`
			FileSize   int64  `json:"fileSize"`
			FileMD5    string `json:"fileMd5"`
			CreateDate string `json:"createDate"`
		} `json:"file"`
	}
	if err := c.uploadCall(ctx, "/person/commitMultiUploadFile", commit, &cr); err != nil {
		return nil, fmt.Errorf("提交上传: %w", err)
	}
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", cr.File.CreateDate, time.FixedZone("CST", 8*3600))
	return &File{
		ID: string(cr.File.UserFileID), ParentID: parentID, Name: cr.File.FileName,
		Size: cr.File.FileSize, MD5: cr.File.FileMD5, Modified: t,
	}, nil
}

// uploadPart 上传单个分片。每次尝试都重新获取上传地址（地址可能过期），
// 单次 PUT 有超时，重试间隔可被 ctx 取消。
func (c *Client) uploadPart(ctx context.Context, uploadID string, partNum int, partMD5 []byte, body *io.SectionReader) error {
	q := orderedValues{
		{"partInfo", fmt.Sprintf("%d-%s", partNum, base64.StdEncoding.EncodeToString(partMD5))},
		{"uploadFileId", uploadID},
	}
	timeout := max(partMinTimeout, time.Duration(body.Size()/partMinRate)*time.Second)

	var lastErr error
	for attempt := 0; attempt < partAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		lastErr = c.putPart(ctx, q, partNum, body, timeout)
		if lastErr == nil {
			return nil
		}
		if IsSessionError(lastErr) {
			return lastErr
		}
	}
	return lastErr
}

func (c *Client) putPart(ctx context.Context, q orderedValues, partNum int, body *io.SectionReader, timeout time.Duration) error {
	var ur struct {
		UploadUrls map[string]struct {
			RequestURL    string `json:"requestURL"`
			RequestHeader string `json:"requestHeader"`
		} `json:"uploadUrls"`
	}
	if err := c.uploadCall(ctx, "/person/getMultiUploadUrls", q, &ur); err != nil {
		return err
	}
	u, ok := ur.UploadUrls[fmt.Sprintf("partNumber_%d", partNum)]
	if !ok || u.RequestURL == "" {
		return errors.New("cloud189: 未获取到分片上传地址")
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodPut, u.RequestURL, body)
	if err != nil {
		return err
	}
	req.ContentLength = body.Size()
	for _, kv := range strings.Split(u.RequestHeader, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(b), 200))
	}
	return nil
}

// orderedValues 保持顺序的参数，用于 AES 加密 params。
type orderedValues [][2]string

func (o orderedValues) encode() string {
	parts := make([]string, len(o))
	for i, kv := range o {
		parts[i] = kv[0] + "=" + kv[1]
	}
	return strings.Join(parts, "&")
}

// uploadCall 调用 upload.cloud.189.cn 的 /person/* 接口（参数 AES 加密 + 签名），带一次自动重登。
func (c *Client) uploadCall(ctx context.Context, p string, params orderedValues, out any) error {
	stale := c.sessionKey()
	err := c.uploadRequest(ctx, p, params, out)
	if err != nil && IsSessionError(err) {
		if rerr := c.reauth(ctx, stale); rerr != nil {
			return fmt.Errorf("%w（重新登录失败: %v）", err, rerr)
		}
		return c.uploadRequest(ctx, p, params, out)
	}
	return err
}

func (c *Client) uploadRequest(ctx context.Context, p string, params orderedValues, out any) error {
	s := c.Session()
	if s == nil {
		return errors.New("cloud189: 未登录")
	}
	enc, err := aesECBEncryptHex(params.encode(), s.SessionSecret)
	if err != nil {
		return err
	}
	full := uploadURL + p
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full+"?params="+enc, nil)
	if err != nil {
		return err
	}
	date := httpDate()
	req.Header.Set("Accept", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Referer", webURL)
	req.Header.Set("Date", date)
	req.Header.Set("SessionKey", s.SessionKey)
	req.Header.Set("X-Request-ID", uuid4())
	req.Header.Set("Signature", signature(s.SessionSecret, s.SessionKey, http.MethodGet, full, date, enc))
	b, err := c.doRaw(req)
	if err != nil {
		return err
	}
	if err := checkErr(b); err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return fmt.Errorf("cloud189: 解析响应失败: %w, body=%s", err, truncate(string(b), 300))
		}
	}
	return nil
}

// hashParts 计算整体 MD5（大写 hex）与每片 MD5（原始字节）。
func hashParts(ctx context.Context, r io.ReaderAt, size, sliceSize int64, progress func(int64, int64)) (string, [][]byte, error) {
	whole := md5.New()
	if size == 0 {
		sum := whole.Sum(nil)
		return strings.ToUpper(hex.EncodeToString(sum)), [][]byte{sum}, nil
	}
	if sliceSize <= 0 {
		sliceSize = size
	}
	var parts [][]byte
	buf := make([]byte, 1<<20)
	for off := int64(0); off < size; off += sliceSize {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		n := min(sliceSize, size-off)
		ph := md5.New()
		if _, err := io.CopyBuffer(io.MultiWriter(whole, ph), io.NewSectionReader(r, off, n), buf); err != nil {
			return "", nil, err
		}
		parts = append(parts, ph.Sum(nil))
		if progress != nil {
			progress(off+n, size)
		}
	}
	return strings.ToUpper(hex.EncodeToString(whole.Sum(nil))), parts, nil
}

// UploadBytes 便捷方法：上传内存数据。
func (c *Client) UploadBytes(ctx context.Context, parentID, name string, data []byte, opt *UploadOptions) (*File, error) {
	return c.Upload(ctx, parentID, name, bytes.NewReader(data), int64(len(data)), opt)
}
