package client

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/cloud_storage/client/cloud189"
)

// 天翼云盘（cloud.189.cn 个人云）备份账号。
//
// 大文件按分卷上传：<name>.001、<name>.002 …，全部分卷传完后最后写入清单
// <name>.c189parts（记录总大小、分卷大小和每卷 MD5）。只有清单存在时这组分卷
// 才被视为一个完整文件，所以上传中断留下的半套分卷不会被当成可用备份。
// 重试上传同一文件时，云端已存在且 MD5 一致的分卷会直接跳过（断点续传）。
// 分卷也可以脱离面板手动恢复：按序号 cat 合并即可。
const (
	tianyiManifestSuffix  = ".c189parts"
	tianyiDefaultPartMB   = 1900
	tianyiMinPartMB       = 100
	tianyiVerifyTTL       = 10 * time.Minute
	tianyiManifestMaxSize = 1 << 20
	tianyiDownloadRetries = 3
)

// tianyiRetryDelay 是分卷下载失败后的重试间隔（测试中会调小）。
var tianyiRetryDelay = 3 * time.Second

// tianyiAPI 是适配层用到的 cloud189.Client 方法，便于测试替换。
type tianyiAPI interface {
	MkdirAll(ctx context.Context, p string) (*cloud189.File, error)
	Stat(ctx context.Context, p string) (*cloud189.File, error)
	List(ctx context.Context, folderID string) ([]cloud189.File, error)
	Upload(ctx context.Context, parentID, name string, r io.ReaderAt, size int64, opt *cloud189.UploadOptions) (*cloud189.File, error)
	Download(ctx context.Context, fileID string, w io.Writer, offset int64) (int64, error)
	Delete(ctx context.Context, files ...*cloud189.File) error
}

type tianyiManifest struct {
	Version  int      `json:"version"`
	Name     string   `json:"name"`
	Size     int64    `json:"size"`
	PartSize int64    `json:"partSize"`
	Parts    int      `json:"parts"`
	PartMD5s []string `json:"partMD5s"`
}

func (m *tianyiManifest) partLen(i int) int64 {
	return min(m.PartSize, m.Size-int64(i)*m.PartSize)
}

func (m *tianyiManifest) validate() error {
	if m.Size <= 0 || m.PartSize <= 0 || m.Parts <= 0 {
		return errors.New("分卷清单内容无效")
	}
	if want := int((m.Size + m.PartSize - 1) / m.PartSize); m.Parts != want {
		return fmt.Errorf("分卷清单内容无效：%d 字节按 %d 字节分卷应为 %d 卷，清单记录 %d 卷", m.Size, m.PartSize, want, m.Parts)
	}
	if len(m.PartMD5s) != m.Parts {
		return errors.New("分卷清单缺少分卷校验值")
	}
	return nil
}

type tianyiClient struct {
	api      tianyiAPI
	partSize int64
}

// ---------- 登录与客户端缓存 ----------

// tianyiEntry 缓存同一账号的登录客户端：会话复用避免频繁登录触发验证码，
// 同时保存等待人工输入验证码的登录状态（验证码与该客户端的 cookie 绑定）。
type tianyiEntry struct {
	client   *cloud189.Client
	loginMu  sync.Mutex
	verified time.Time
}

var (
	tianyiMu      sync.Mutex
	tianyiClients = map[string]*tianyiEntry{}
)

// tianyiSecurityError 是天翼云盘内容安全检查拒绝上传（文件 MD5 命中黑名单等），
// 不是登录问题，重新登录或输入验证码都没有用。
type tianyiSecurityError struct{ err error }

func (e *tianyiSecurityError) Error() string {
	return "天翼云盘内容安全检查未通过（文件 MD5 命中黑名单），该文件被拒绝上传；这不是登录或验证码问题: " + e.err.Error()
}

func (e *tianyiSecurityError) Unwrap() error { return e.err }

func explainTianYiError(err error) error {
	var ae *cloud189.APIError
	if errors.As(err, &ae) && ae.Code == "InfoSecurityErrorCode" {
		return &tianyiSecurityError{err: err}
	}
	return err
}

func NewTianYiClient(vars map[string]interface{}) (*tianyiClient, error) {
	return NewTianYiClientWithContext(context.Background(), vars)
}

func NewTianYiClientWithContext(ctx context.Context, vars map[string]interface{}) (*tianyiClient, error) {
	username := strings.TrimSpace(tianyiVar(vars, "username"))
	password := tianyiVar(vars, "password")
	if username == "" || password == "" {
		return nil, errors.New("天翼云盘账号或密码不能为空")
	}
	partSize, err := tianyiPartSize(vars)
	if err != nil {
		return nil, err
	}
	entry := tianyiEntryFor(username, password)
	if err := entry.login(ctx, tianyiVar(vars, "captcha_code")); err != nil {
		return nil, err
	}
	return &tianyiClient{api: entry.client, partSize: partSize}, nil
}

func tianyiVar(vars map[string]interface{}, key string) string {
	v, ok := vars[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

// tianyiPartSize 决定分卷大小（0 = 不分卷，整包上传）。
//
//   - split=false：不分卷，无论文件多大都整包上传。
//   - split=true 或未设置（旧账号）：分卷，单卷默认 1900 MB；
//     part_size_mb 可覆盖单卷大小（不小于 100 MB）。
func tianyiPartSize(vars map[string]interface{}) (int64, error) {
	switch strings.ToLower(strings.TrimSpace(tianyiVar(vars, "split"))) {
	case "false", "0", "no", "off":
		return 0, nil
	}
	raw := strings.TrimSpace(tianyiVar(vars, "part_size_mb"))
	if raw == "" {
		return tianyiDefaultPartMB << 20, nil
	}
	mb, err := strconv.ParseFloat(raw, 64)
	if err != nil || mb < 0 || mb != math.Trunc(mb) || mb > 1<<20 {
		return 0, fmt.Errorf("天翼云盘分卷大小无效：%s", raw)
	}
	if mb == 0 {
		return 0, nil
	}
	if mb < tianyiMinPartMB {
		return 0, fmt.Errorf("天翼云盘分卷大小不能小于 %d MB", tianyiMinPartMB)
	}
	return int64(mb) << 20, nil
}

func tianyiEntryFor(username, password string) *tianyiEntry {
	sum := sha256.Sum256([]byte(username + "\x00" + password))
	key := hex.EncodeToString(sum[:])

	tianyiMu.Lock()
	defer tianyiMu.Unlock()
	if e, ok := tianyiClients[key]; ok {
		return e
	}
	sessionFile := ""
	if dir := tianyiSessionDir(); dir != "" {
		userSum := sha256.Sum256([]byte(username))
		sessionFile = path.Join(dir, hex.EncodeToString(userSum[:8])+".json")
	}
	e := &tianyiEntry{client: cloud189.New(cloud189.Config{
		Username:    username,
		Password:    password,
		SessionFile: sessionFile,
		HTTPClient:  newTianYiHTTPClient(),
	})}
	tianyiClients[key] = e
	return e
}

// tianyiSessionDir 保存登录会话（sessionKey / accessToken），不含账号密码。
func tianyiSessionDir() string {
	if global.Dir.DataDir == "" {
		return ""
	}
	dir := path.Join(global.Dir.DataDir, "cloud189")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tianyiLogf("create cloud189 session dir %s failed, err: %v", dir, err)
		return ""
	}
	return dir
}

func (e *tianyiEntry) login(ctx context.Context, captcha string) error {
	e.loginMu.Lock()
	defer e.loginMu.Unlock()

	if captcha != "" {
		err := e.client.LoginWithCaptcha(ctx, captcha)
		if err == nil {
			e.verified = time.Now()
			return nil
		}
		// 没有待完成的验证码登录（例如已被使用）：按普通流程校验会话即可。
		if !errors.Is(err, cloud189.ErrCaptchaExpired) {
			// 验证码错误：重新发起登录拿新的验证码。
			if lerr := e.client.Login(ctx); lerr != nil {
				if _, ok := cloud189.IsCaptchaRequired(lerr); ok {
					return fmt.Errorf("验证码登录失败（%v），请输入新的验证码: %w", err, lerr)
				}
				return fmt.Errorf("天翼云盘登录失败: %w", lerr)
			}
			e.verified = time.Now()
			return nil
		}
	}
	if !e.verified.IsZero() && time.Since(e.verified) < tianyiVerifyTTL {
		return nil
	}
	if err := e.client.EnsureLogin(ctx); err != nil {
		if _, ok := cloud189.IsCaptchaRequired(err); ok {
			return fmt.Errorf("天翼云盘登录需要图形验证码：请到 面板设置 → 备份账号 编辑该账号，点击「测试连接」后输入验证码: %w", err)
		}
		return fmt.Errorf("天翼云盘登录失败: %w", err)
	}
	e.verified = time.Now()
	return nil
}

// newTianYiHTTPClient 直连不走代理：天翼云盘是大陆服务，代理出口容易触发风控。
func newTianYiHTTPClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 2 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
	}}
}

func tianyiLogf(format string, args ...interface{}) {
	if global.LOG != nil {
		global.LOG.Warnf(format, args...)
	}
}

// ---------- 路径与分卷命名 ----------

func tianyiClean(p string) string {
	return path.Clean("/" + strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")))
}

func tianyiPartName(name string, i int) string {
	return fmt.Sprintf("%s.%03d", name, i+1)
}

func tianyiManifestName(name string) string { return name + tianyiManifestSuffix }

// tianyiSplitPartName 把 "<base>.NNN" 拆成 base 和 0 起的分卷序号。
func tianyiSplitPartName(n string) (string, int, bool) {
	i := strings.LastIndexByte(n, '.')
	if i <= 0 {
		return "", 0, false
	}
	suffix := n[i+1:]
	if len(suffix) < 3 || strings.Trim(suffix, "0123456789") != "" {
		return "", 0, false
	}
	idx, err := strconv.Atoi(suffix)
	if err != nil || idx < 1 {
		return "", 0, false
	}
	return n[:i], idx - 1, true
}

// tianyiMergeNames 把目录列表里的分卷组合并成一个文件名，隐藏分卷和清单。
// 没有清单的残缺分卷（上传未完成）照原样列出，不冒充完整文件。
func tianyiMergeNames(items []cloud189.File) []string {
	complete := map[string]bool{}
	for _, it := range items {
		if !it.IsDir && strings.HasSuffix(it.Name, tianyiManifestSuffix) {
			complete[strings.TrimSuffix(it.Name, tianyiManifestSuffix)] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, it := range items {
		if it.IsDir {
			add(it.Name)
			continue
		}
		if base, ok := strings.CutSuffix(it.Name, tianyiManifestSuffix); ok {
			add(base)
			continue
		}
		if base, _, ok := tianyiSplitPartName(it.Name); ok && complete[base] {
			continue
		}
		add(it.Name)
	}
	return out
}

func tianyiIndex(items []cloud189.File) map[string]cloud189.File {
	idx := make(map[string]cloud189.File, len(items))
	for _, it := range items {
		// 同名时文件优先于目录（列表里目录在前、文件在后）。
		idx[it.Name] = it
	}
	return idx
}

// lookup 列出 p 的上级目录；上级目录不存在时 idx 为 nil。
func (t *tianyiClient) lookup(ctx context.Context, p string) (map[string]cloud189.File, string, error) {
	p = tianyiClean(p)
	name := path.Base(p)
	dir, err := t.api.Stat(ctx, path.Dir(p))
	if err != nil {
		if errors.Is(err, cloud189.ErrNotFound) {
			return nil, name, nil
		}
		return nil, name, err
	}
	if !dir.IsDir {
		return nil, name, nil
	}
	items, err := t.api.List(ctx, dir.ID)
	if err != nil {
		return nil, name, err
	}
	return tianyiIndex(items), name, nil
}

func (t *tianyiClient) loadManifest(ctx context.Context, f cloud189.File) (*tianyiManifest, error) {
	if f.Size > tianyiManifestMaxSize {
		return nil, fmt.Errorf("分卷清单 %s 过大", f.Name)
	}
	var buf bytes.Buffer
	if _, err := t.api.Download(ctx, f.ID, &buf, 0); err != nil {
		return nil, fmt.Errorf("读取分卷清单 %s 失败: %w", f.Name, err)
	}
	var m tianyiManifest
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		return nil, fmt.Errorf("解析分卷清单 %s 失败: %w", f.Name, err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	return &m, nil
}

// setMembers 返回 name 对应的清单和全部分卷（不含同名整文件）。
func setMembers(idx map[string]cloud189.File, name string) []cloud189.File {
	var out []cloud189.File
	for n, f := range idx {
		if f.IsDir {
			continue
		}
		if n == tianyiManifestName(name) {
			out = append(out, f)
			continue
		}
		if base, _, ok := tianyiSplitPartName(n); ok && base == name {
			out = append(out, f)
		}
	}
	return out
}

func (t *tianyiClient) deleteFiles(ctx context.Context, files []cloud189.File) error {
	if len(files) == 0 {
		return nil
	}
	ptrs := make([]*cloud189.File, len(files))
	for i := range files {
		ptrs[i] = &files[i]
	}
	return t.api.Delete(ctx, ptrs...)
}

func md5Of(ctx context.Context, r io.ReaderAt, size int64) (string, error) {
	h := md5.New()
	buf := make([]byte, 1<<20)
	sec := io.NewSectionReader(r, 0, size)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := sec.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

// ---------- CloudStorageClient ----------

func (t *tianyiClient) ListBuckets() ([]interface{}, error) {
	return nil, nil
}

func (t *tianyiClient) Upload(ctx context.Context, src, target string) (bool, error) {
	target = tianyiClean(target)
	name := path.Base(target)
	if target == "/" {
		return false, errors.New("天翼云盘上传路径不能是根目录")
	}
	f, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	size := st.Size()

	dir, err := t.api.MkdirAll(ctx, path.Dir(target))
	if err != nil {
		return false, fmt.Errorf("创建天翼云盘目录 %s 失败: %w", path.Dir(target), err)
	}
	items, err := t.api.List(ctx, dir.ID)
	if err != nil {
		return false, err
	}
	idx := tianyiIndex(items)

	if t.partSize <= 0 || size <= t.partSize {
		if _, err := t.api.Upload(ctx, dir.ID, name, f, size, &cloud189.UploadOptions{Overwrite: true}); err != nil {
			return false, fmt.Errorf("上传到天翼云盘失败: %w", explainTianYiError(err))
		}
		// 同名旧分卷组已被整文件取代，清掉避免读到旧数据。
		if err := t.deleteFiles(ctx, setMembers(idx, name)); err != nil {
			tianyiLogf("remove stale cloud189 parts of %s failed, err: %v", target, err)
		}
		return true, nil
	}

	parts := int((size + t.partSize - 1) / t.partSize)
	// 先删旧清单：上传期间这组文件对外不可见，不会读到新旧混杂的分卷。
	if mf, ok := idx[tianyiManifestName(name)]; ok && !mf.IsDir {
		if err := t.deleteFiles(ctx, []cloud189.File{mf}); err != nil {
			return false, fmt.Errorf("删除旧分卷清单失败: %w", err)
		}
	}
	md5s := make([]string, parts)
	for i := 0; i < parts; i++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		off := int64(i) * t.partSize
		n := min(t.partSize, size-off)
		sec := io.NewSectionReader(f, off, n)
		pname := tianyiPartName(name, i)
		if ex, ok := idx[pname]; ok && !ex.IsDir && ex.Size == n && ex.MD5 != "" {
			sum, err := md5Of(ctx, sec, n)
			if err != nil {
				return false, err
			}
			if strings.EqualFold(sum, ex.MD5) {
				md5s[i] = sum
				continue
			}
		}
		uf, err := t.api.Upload(ctx, dir.ID, pname, sec, n, &cloud189.UploadOptions{Overwrite: true})
		if err != nil {
			return false, fmt.Errorf("上传分卷 %d/%d（%s）到天翼云盘失败，已上传的分卷重试时会自动跳过: %w", i+1, parts, pname, explainTianYiError(err))
		}
		sum := strings.ToUpper(uf.MD5)
		if sum == "" {
			if sum, err = md5Of(ctx, sec, n); err != nil {
				return false, err
			}
		}
		md5s[i] = sum
	}

	m := tianyiManifest{Version: 1, Name: name, Size: size, PartSize: t.partSize, Parts: parts, PartMD5s: md5s}
	raw, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	if _, err := t.api.Upload(ctx, dir.ID, tianyiManifestName(name), bytes.NewReader(raw), int64(len(raw)), &cloud189.UploadOptions{Overwrite: true}); err != nil {
		return false, fmt.Errorf("写入天翼云盘分卷清单失败: %w", err)
	}

	// 清理同名旧整文件和超出本次卷数的旧分卷。
	var stale []cloud189.File
	if ex, ok := idx[name]; ok && !ex.IsDir {
		stale = append(stale, ex)
	}
	for n, ex := range idx {
		if base, i, ok := tianyiSplitPartName(n); ok && base == name && i >= parts && !ex.IsDir {
			stale = append(stale, ex)
		}
	}
	if err := t.deleteFiles(ctx, stale); err != nil {
		tianyiLogf("remove stale cloud189 files of %s failed, err: %v", target, err)
	}
	return true, nil
}

func (t *tianyiClient) Download(src, target string) (bool, error) {
	ctx := context.Background()
	idx, name, err := t.lookup(ctx, src)
	if err != nil {
		return false, err
	}
	if idx == nil {
		return false, fmt.Errorf("天翼云盘文件不存在: %s", src)
	}

	var (
		files []cloud189.File
		sizes []int64
		sums  []string
	)
	if f, ok := idx[name]; ok && !f.IsDir {
		files, sizes, sums = []cloud189.File{f}, []int64{f.Size}, []string{f.MD5}
	} else if mf, ok := idx[tianyiManifestName(name)]; ok && !mf.IsDir {
		m, err := t.loadManifest(ctx, mf)
		if err != nil {
			return false, err
		}
		for i := 0; i < m.Parts; i++ {
			pname := tianyiPartName(name, i)
			pf, ok := idx[pname]
			if !ok || pf.IsDir {
				return false, fmt.Errorf("天翼云盘分卷 %s 缺失", pname)
			}
			if pf.Size != m.partLen(i) {
				return false, fmt.Errorf("天翼云盘分卷 %s 大小 %d 与清单记录 %d 不符", pname, pf.Size, m.partLen(i))
			}
			files = append(files, pf)
			sizes = append(sizes, m.partLen(i))
			sums = append(sums, m.PartMD5s[i])
		}
	} else {
		return false, fmt.Errorf("天翼云盘文件不存在: %s", src)
	}

	tmp := target + ".part"
	if err := t.downloadParts(ctx, tmp, files, sizes, sums); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, nil
}

// downloadParts 依次下载各卷并拼接到 tmp，逐卷校验大小和 MD5，失败的卷整卷重下。
func (t *tianyiClient) downloadParts(ctx context.Context, tmp string, files []cloud189.File, sizes []int64, sums []string) error {
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	var off int64
	for i, f := range files {
		var lastErr error
		for attempt := 0; attempt < tianyiDownloadRetries; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(attempt) * tianyiRetryDelay):
				}
			}
			if err := out.Truncate(off); err != nil {
				return err
			}
			if _, err := out.Seek(off, io.SeekStart); err != nil {
				return err
			}
			h := md5.New()
			n, err := t.api.Download(ctx, f.ID, io.MultiWriter(out, h), 0)
			if err == nil && n != sizes[i] {
				err = fmt.Errorf("大小 %d 与预期 %d 不符", n, sizes[i])
			}
			if err == nil && sums[i] != "" {
				if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, sums[i]) {
					err = fmt.Errorf("MD5 校验失败（%s ≠ %s）", got, sums[i])
				}
			}
			lastErr = err
			if err == nil {
				break
			}
		}
		if lastErr != nil {
			return fmt.Errorf("从天翼云盘下载 %s 失败: %w", f.Name, lastErr)
		}
		off += sizes[i]
	}
	return out.Sync()
}

func (t *tianyiClient) Exist(p string) (bool, error) {
	if tianyiClean(p) == "/" {
		return true, nil
	}
	idx, name, err := t.lookup(context.Background(), p)
	if err != nil || idx == nil {
		return false, err
	}
	if _, ok := idx[name]; ok {
		return true, nil
	}
	_, ok := idx[tianyiManifestName(name)]
	return ok, nil
}

func (t *tianyiClient) Size(p string) (int64, error) {
	ctx := context.Background()
	idx, name, err := t.lookup(ctx, p)
	if err != nil {
		return 0, err
	}
	if idx != nil {
		if f, ok := idx[name]; ok && !f.IsDir {
			return f.Size, nil
		}
		if mf, ok := idx[tianyiManifestName(name)]; ok && !mf.IsDir {
			m, err := t.loadManifest(ctx, mf)
			if err != nil {
				return 0, err
			}
			return m.Size, nil
		}
	}
	return 0, fmt.Errorf("天翼云盘文件不存在: %s", p)
}

func (t *tianyiClient) Delete(p string) (bool, error) {
	if tianyiClean(p) == "/" {
		return false, errors.New("不能删除天翼云盘根目录")
	}
	ctx := context.Background()
	idx, name, err := t.lookup(ctx, p)
	if err != nil {
		return false, err
	}
	if idx == nil {
		return true, nil
	}
	targets := setMembers(idx, name)
	if f, ok := idx[name]; ok {
		targets = append(targets, f)
	}
	if err := t.deleteFiles(ctx, targets); err != nil {
		return false, err
	}
	return true, nil
}

func (t *tianyiClient) ListObjects(prefix string) ([]string, error) {
	ctx := context.Background()
	dir, err := t.api.Stat(ctx, tianyiClean(prefix))
	if err != nil {
		if errors.Is(err, cloud189.ErrNotFound) {
			return []string{}, nil
		}
		return nil, err
	}
	if !dir.IsDir {
		return []string{dir.Name}, nil
	}
	items, err := t.api.List(ctx, dir.ID)
	if err != nil {
		return nil, err
	}
	return tianyiMergeNames(items), nil
}
