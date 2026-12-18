package cloud189

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

// File 云盘文件或目录。
type File struct {
	ID       string    `json:"id"`
	ParentID string    `json:"parentId"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	MD5      string    `json:"md5"`
	IsDir    bool      `json:"isDir"`
	Modified time.Time `json:"modified"`
}

// ErrNotFound 路径不存在。
var ErrNotFound = errors.New("cloud189: 文件或目录不存在")

type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	*f = flexID(strings.Trim(string(b), `"`))
	return nil
}

type rawFile struct {
	ID         flexID `json:"id"`
	ParentID   flexID `json:"parentId"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	MD5        string `json:"md5"`
	LastOpTime string `json:"lastOpTime"`
	CreateDate string `json:"createDate"`
}

func (r rawFile) toFile(dir bool) File {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", r.LastOpTime, time.FixedZone("CST", 8*3600))
	return File{ID: string(r.ID), ParentID: string(r.ParentID), Name: r.Name, Size: r.Size, MD5: r.MD5, IsDir: dir, Modified: t}
}

// List 列出目录（按 folderID），自动翻页。
func (c *Client) List(ctx context.Context, folderID string) ([]File, error) {
	var out []File
	const pageSize = 500
	for page := 1; ; page++ {
		q := url.Values{
			"folderId":   {folderID},
			"fileType":   {"0"},
			"mediaAttr":  {"0"},
			"iconOption": {"5"},
			"pageNum":    {fmt.Sprint(page)},
			"pageSize":   {fmt.Sprint(pageSize)},
			"recursive":  {"0"},
			"orderBy":    {"filename"},
			"descending": {"false"},
		}
		var r struct {
			FileListAO struct {
				Count      int       `json:"count"`
				FileList   []rawFile `json:"fileList"`
				FolderList []rawFile `json:"folderList"`
			} `json:"fileListAO"`
		}
		if err := c.call(ctx, http.MethodGet, apiURL+"/listFiles.action", q, nil, nil, &r); err != nil {
			return nil, err
		}
		for _, d := range r.FileListAO.FolderList {
			out = append(out, d.toFile(true))
		}
		for _, f := range r.FileListAO.FileList {
			out = append(out, f.toFile(false))
		}
		n := len(r.FileListAO.FileList) + len(r.FileListAO.FolderList)
		if n == 0 || len(out) >= r.FileListAO.Count {
			break
		}
	}
	return out, nil
}

func cleanPath(p string) string {
	p = path.Clean("/" + strings.TrimSpace(p))
	return p
}

// Stat 按路径（如 /a/b/c.txt）查找文件或目录。根目录返回 ID=-11。
func (c *Client) Stat(ctx context.Context, p string) (*File, error) {
	p = cleanPath(p)
	cur := &File{ID: RootFolderID, Name: "/", IsDir: true}
	if p == "/" {
		return cur, nil
	}
	for _, seg := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if !cur.IsDir {
			return nil, ErrNotFound
		}
		items, err := c.List(ctx, cur.ID)
		if err != nil {
			return nil, err
		}
		var next *File
		for i := range items {
			if items[i].Name == seg {
				next = &items[i]
				break
			}
		}
		if next == nil {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
		}
		cur = next
	}
	return cur, nil
}

// ListPath 按路径列目录。
func (c *Client) ListPath(ctx context.Context, p string) ([]File, error) {
	f, err := c.Stat(ctx, p)
	if err != nil {
		return nil, err
	}
	if !f.IsDir {
		return nil, fmt.Errorf("cloud189: %s 不是目录", p)
	}
	return c.List(ctx, f.ID)
}

// Mkdir 在 parentID 下创建目录，返回新目录。
func (c *Client) Mkdir(ctx context.Context, parentID, name string) (*File, error) {
	form := url.Values{"parentFolderId": {parentID}, "folderName": {name}, "relativePath": {""}}
	var r rawFile
	if err := c.call(ctx, http.MethodPost, apiURL+"/createFolder.action", nil, nil, form, &r); err != nil {
		return nil, err
	}
	f := r.toFile(true)
	return &f, nil
}

// MkdirAll 按路径逐级创建目录（已存在则复用），返回最末级目录。
func (c *Client) MkdirAll(ctx context.Context, p string) (*File, error) {
	p = cleanPath(p)
	cur := &File{ID: RootFolderID, Name: "/", IsDir: true}
	if p == "/" {
		return cur, nil
	}
	for _, seg := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		items, err := c.List(ctx, cur.ID)
		if err != nil {
			return nil, err
		}
		var next *File
		for i := range items {
			if items[i].Name == seg {
				if !items[i].IsDir {
					return nil, fmt.Errorf("cloud189: %s 已存在且不是目录", seg)
				}
				next = &items[i]
				break
			}
		}
		if next == nil {
			if next, err = c.Mkdir(ctx, cur.ID, seg); err != nil {
				return nil, err
			}
		}
		cur = next
	}
	return cur, nil
}

// DownloadURL 获取文件直链（有时效）。
func (c *Client) DownloadURL(ctx context.Context, fileID string) (string, error) {
	q := url.Values{"fileId": {fileID}, "dt": {"3"}, "flag": {"1"}}
	var r struct {
		FileDownloadURL string `json:"fileDownloadUrl"`
	}
	if err := c.call(ctx, http.MethodGet, apiURL+"/getFileDownloadUrl.action", q, nil, nil, &r); err != nil {
		return "", err
	}
	u := strings.ReplaceAll(r.FileDownloadURL, "&amp;", "&")
	u = strings.Replace(u, "http://", "https://", 1)
	if u == "" {
		return "", errors.New("cloud189: 下载地址为空")
	}
	return u, nil
}

// Download 下载文件到 w。支持 offset>0 做断点续传。
func (c *Client) Download(ctx context.Context, fileID string, w io.Writer, offset int64) (int64, error) {
	u, err := c.DownloadURL(ctx, fileID)
	if err != nil {
		return 0, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", defaultUA)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return 0, fmt.Errorf("cloud189: 下载失败 HTTP %d: %s", resp.StatusCode, b)
	}
	// 续传时服务端若忽略 Range 返回整个文件，追加写会把文件写坏，必须拒绝。
	if offset > 0 && resp.StatusCode != http.StatusPartialContent {
		return 0, ErrRangeUnsupported
	}
	return io.Copy(w, resp.Body)
}

// ErrRangeUnsupported 续传请求未得到 206 响应，调用方需从头重新下载。
var ErrRangeUnsupported = errors.New("cloud189: 服务端未按 Range 返回，无法断点续传")

// DownloadToFile 按云盘路径下载到本地文件。
func (c *Client) DownloadToFile(ctx context.Context, remotePath, localPath string) (int64, error) {
	f, err := c.Stat(ctx, remotePath)
	if err != nil {
		return 0, err
	}
	if f.IsDir {
		return 0, fmt.Errorf("cloud189: %s 是目录", remotePath)
	}
	tmp := localPath + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	n, err := c.Download(ctx, f.ID, out, 0)
	cerr := out.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return n, err
	}
	return n, os.Rename(tmp, localPath)
}

// Rename 重命名文件或目录。
func (c *Client) Rename(ctx context.Context, f *File, newName string) error {
	if f.IsDir {
		return c.call(ctx, http.MethodPost, apiURL+"/renameFolder.action", nil, nil,
			url.Values{"folderId": {f.ID}, "destFolderName": {newName}}, nil)
	}
	return c.call(ctx, http.MethodPost, apiURL+"/renameFile.action", nil, nil,
		url.Values{"fileId": {f.ID}, "destFileName": {newName}}, nil)
}

// Delete 删除文件或目录（进回收站）。
func (c *Client) Delete(ctx context.Context, files ...*File) error {
	return c.batch(ctx, "DELETE", "", files)
}

// Move 移动到目标目录。
func (c *Client) Move(ctx context.Context, targetFolderID string, files ...*File) error {
	return c.batch(ctx, "MOVE", targetFolderID, files)
}

// Copy 复制到目标目录。
func (c *Client) Copy(ctx context.Context, targetFolderID string, files ...*File) error {
	return c.batch(ctx, "COPY", targetFolderID, files)
}

func (c *Client) batch(ctx context.Context, typ, target string, files []*File) error {
	type info struct {
		FileID   string `json:"fileId"`
		FileName string `json:"fileName"`
		IsFolder int    `json:"isFolder"`
	}
	var infos []info
	for _, f := range files {
		d := 0
		if f.IsDir {
			d = 1
		}
		infos = append(infos, info{f.ID, f.Name, d})
	}
	ti, _ := json.Marshal(infos)
	form := url.Values{"type": {typ}, "taskInfos": {string(ti)}, "targetFolderId": {target}}
	var r struct {
		TaskID string `json:"taskId"`
	}
	if err := c.call(ctx, http.MethodPost, apiURL+"/batch/createBatchTask.action", nil, nil, form, &r); err != nil {
		return err
	}
	for i := 0; i < 60; i++ {
		var st struct {
			TaskStatus int `json:"taskStatus"`
		}
		if err := c.call(ctx, http.MethodPost, apiURL+"/batch/checkBatchTask.action", nil, nil,
			url.Values{"type": {typ}, "taskId": {r.TaskID}}, &st); err != nil {
			return err
		}
		switch st.TaskStatus {
		case 4:
			return nil
		case 2:
			return errors.New("cloud189: 批量任务存在冲突")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("cloud189: 批量任务超时")
}

// UserInfo 获取账号容量信息，也用于校验会话是否有效。
type UserInfo struct {
	Capacity  int64 `json:"capacity"`
	Available int64 `json:"available"`
}

// UserInfo 获取容量信息；会话失效时自动重新登录后重试。
func (c *Client) UserInfo(ctx context.Context) (*UserInfo, error) {
	stale := c.sessionKey()
	info, err := c.userInfo(ctx)
	if err != nil && IsSessionError(err) {
		if rerr := c.reauth(ctx, stale); rerr != nil {
			return nil, fmt.Errorf("%w（重新登录失败: %v）", err, rerr)
		}
		return c.userInfo(ctx)
	}
	return info, err
}

// userInfo 不带重登，用于 EnsureLogin 校验会话。
func (c *Client) userInfo(ctx context.Context) (*UserInfo, error) {
	var r struct {
		CloudCapacityInfo struct {
			TotalSize int64 `json:"totalSize"`
			FreeSize  int64 `json:"freeSize"`
		} `json:"cloudCapacityInfo"`
	}
	if err := c.signedRequest(ctx, http.MethodGet, apiURL+"/portal/getUserSizeInfo.action", nil, nil, nil, &r); err != nil {
		return nil, err
	}
	return &UserInfo{Capacity: r.CloudCapacityInfo.TotalSize, Available: r.CloudCapacityInfo.FreeSize}, nil
}
