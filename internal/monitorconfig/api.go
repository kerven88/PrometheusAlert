package monitorconfig

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const maxMessage = 8 << 20

type Change struct {
	Action, Name, Revision, Content string
}

type Result struct {
	Files                   []string
	Name, Revision, Content string
	Message                 string
}

type API struct {
	dir, token  string
	reloadURL   *url.URL
	reloadToken string
	mu          sync.Mutex
}

func URL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("expected an HTTP(S) URL without credentials, query or fragment")
	}
	return u, nil
}

var client = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func NewAPI(dir, token, reloadBase, reloadToken string) (*API, error) {
	if !filepath.IsAbs(dir) || len(token) < 32 {
		return nil, errors.New("an absolute configuration directory and a token of at least 32 bytes are required")
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve configuration directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("configuration directory is not accessible")
	}
	reload, err := URL(reloadBase)
	if err != nil {
		return nil, fmt.Errorf("reload base URL: %w", err)
	}
	return &API{dir: dir, token: token, reloadURL: reload.JoinPath("-/reload"), reloadToken: reloadToken}, nil
}

func respond(w http.ResponseWriter, status int, result Result) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

func (api *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	expected := sha256.Sum256([]byte("Bearer " + api.token))
	provided := sha256.Sum256([]byte(r.Header.Get("Authorization")))
	if subtle.ConstantTimeCompare(provided[:], expected[:]) != 1 {
		respond(w, http.StatusUnauthorized, Result{Message: "配置 API 令牌无效"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		api.mu.Lock()
		status, result := api.read(r.URL.Query().Get("name"))
		api.mu.Unlock()
		respond(w, status, result)
	case http.MethodPost:
		var change Change
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMessage))
		if decoder.Decode(&change) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
			respond(w, http.StatusBadRequest, Result{Message: "无效的配置请求"})
			return
		}
		api.mu.Lock()
		status, result := api.apply(change)
		api.mu.Unlock()
		respond(w, status, result)
	default:
		w.Header().Set("Allow", "GET, POST")
		respond(w, http.StatusMethodNotAllowed, Result{Message: "不支持的请求方法"})
	}
}

func (api *API) read(name string) (int, Result) {
	files, err := os.ReadDir(api.dir)
	if err != nil {
		return http.StatusServiceUnavailable, Result{Message: "无法读取配置目录"}
	}
	result := Result{}
	for _, file := range files {
		if file.Type().IsRegular() && monitorConfigName.MatchString(file.Name()) {
			result.Files = append(result.Files, file.Name())
		}
	}
	if name == "" {
		return http.StatusOK, result
	}
	if !monitorConfigName.MatchString(name) {
		return http.StatusBadRequest, Result{Message: "请输入有效的 .yaml 或 .yml 文件名"}
	}
	content, _, err := readMonitorConfig(filepath.Join(api.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return http.StatusNotFound, Result{Message: "配置文件不存在"}
	}
	if err != nil {
		return http.StatusUnprocessableEntity, Result{Message: "配置文件须为不超过 1 MiB 的可读普通文件"}
	}
	result.Name, result.Content = name, string(content)
	result.Revision = fmt.Sprintf("%x", sha256.Sum256(content))
	return http.StatusOK, result
}

func (api *API) apply(change Change) (int, Result) {
	if change.Action == "reload" {
		return api.reload(false)
	}
	if !monitorConfigName.MatchString(change.Name) {
		return http.StatusBadRequest, Result{Message: "请输入有效的 .yaml 或 .yml 文件名"}
	}
	path := filepath.Join(api.dir, change.Name)
	content, mode, err := readMonitorConfig(path)
	exists := err == nil
	revision := ""
	if exists {
		revision = fmt.Sprintf("%x", sha256.Sum256(content))
	} else if !errors.Is(err, os.ErrNotExist) {
		return http.StatusUnprocessableEntity, Result{Message: "配置文件须为不超过 1 MiB 的可读普通文件"}
	}
	if change.Revision != revision {
		return http.StatusConflict, Result{Message: "文件已变更，请重新打开后再操作"}
	}
	switch change.Action {
	case "save":
		if !validMonitorYAML([]byte(change.Content)) {
			return http.StatusUnprocessableEntity, Result{Message: "配置须为不超过 1 MiB 的单个 YAML 映射"}
		}
		err = writeMonitorConfig(path, []byte(change.Content), mode, exists)
	case "delete":
		if !exists {
			return http.StatusNotFound, Result{Message: "配置文件不存在"}
		}
		err = os.Remove(path)
	default:
		return http.StatusBadRequest, Result{Message: "无效的操作"}
	}
	if errors.Is(err, os.ErrExist) {
		return http.StatusConflict, Result{Message: "文件已存在，请重新打开后再操作"}
	}
	if err != nil {
		return http.StatusInternalServerError, Result{Message: "无法修改配置文件"}
	}
	return api.reload(true)
}

func (api *API) reload(changed bool) (int, Result) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api.reloadURL.String(), nil)
	if err == nil {
		if api.reloadToken != "" {
			req.Header.Set("Authorization", "Bearer "+api.reloadToken)
		}
		var res *http.Response
		res, err = client.Do(req)
		if err == nil {
			defer res.Body.Close()
			if res.StatusCode >= 200 && res.StatusCode < 300 {
				return http.StatusOK, Result{}
			}
			err = errors.New("HTTP " + strconv.Itoa(res.StatusCode))
		}
	}
	message := "重新加载失败或未收到确认"
	if changed {
		message = "文件已修改，但" + message
	}
	// A transport error can contain deployment URLs, so only surface HTTP status.
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		message += "（" + err.Error() + "）"
	}
	return http.StatusAccepted, Result{Message: message + "。请检查监控服务日志后重试。"}
}

// Call forwards console operations to the configured file API.
func Call(ctx context.Context, endpoint *url.URL, token, name string, change *Change) (int, Result, error) {
	target := *endpoint
	method := http.MethodGet
	var body io.Reader
	if change == nil {
		query := target.Query()
		query.Set("name", name)
		target.RawQuery = query.Encode()
	} else {
		method = http.MethodPost
		raw, err := json.Marshal(change)
		if err != nil {
			return 0, Result{}, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return 0, Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if change != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, Result{}, err
	}
	defer res.Body.Close()
	var result Result
	err = json.NewDecoder(io.LimitReader(res.Body, maxMessage)).Decode(&result)
	return res.StatusCode, result, err
}
